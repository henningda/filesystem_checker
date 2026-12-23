// Copyright 2017 Teralytics.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"log"
	"strings"
	"sync"
	"time"
)

// FilesystemChecker checks one path. It is made once, when the program
// starts, and used by every scrape, so that it knows whether its previous
// check of the path is still running.
type FilesystemChecker struct {
	directory string

	mu      sync.Mutex
	running *checkRun // the check that has not returned yet, or nil
}

// checkRun is one check of a path. result is set before done is closed.
type checkRun struct {
	start    time.Time
	done     chan struct{}
	result   *LivenessCheck
	timedOut bool // a scrape gave up waiting for this check (guarded by FilesystemChecker.mu)
}

// LivenessCheck is the result that Check() returns.
type LivenessCheck struct {
	err      bool
	live     bool
	timedOut bool
	children int
	duration float64
}

// NewFilesystemChecker returns the checker of one path.
func NewFilesystemChecker(directory string) *FilesystemChecker {
	return &FilesystemChecker{directory: directory}
}

// Check starts a check of the path, or joins the check that an earlier scrape
// started and that has not returned yet. It returns a function that waits for
// the result for at most timeout from now.
//
// A check that has not returned by then is reported as failed and timed out,
// with the time since it started as its duration. It is left running: a read
// that hangs in the kernel cannot be stopped from here. Because the next
// scrape joins it instead of starting another, a path that hangs holds only
// one goroutine (and one thread), and no scrape waits longer than timeout.
func (x *FilesystemChecker) Check(timeout time.Duration) func() *LivenessCheck {
	timer := time.NewTimer(timeout)

	x.mu.Lock()
	r := x.running
	if r == nil {
		r = &checkRun{start: time.Now(), done: make(chan struct{})}
		x.running = r
		go x.run(r)
	}
	x.mu.Unlock()

	return func() *LivenessCheck {
		defer timer.Stop()
		select {
		case <-r.done:
			return r.result
		case <-timer.C:
		}
		// A scrape waits for its paths one after the other, so when an
		// earlier path used up the time limit, both the timer and the result
		// of this path can be ready here, and select picks one of them at
		// random. Look at the check again: a check that has returned is
		// never reported as timed out.
		select {
		case <-r.done:
			return r.result
		default:
		}
		hung := time.Since(r.start)
		x.mu.Lock()
		first := !r.timedOut
		r.timedOut = true
		x.mu.Unlock()
		if first {
			log.Printf("Error: check of %s has not returned after %s", x.directory, hung.Round(100*time.Millisecond))
		}
		return &LivenessCheck{err: true, timedOut: true, duration: hung.Seconds()}
	}
}

// run does the check and hands the result to every scrape waiting for it.
func (x *FilesystemChecker) run(r *checkRun) {
	verboseLog("Starting liveness check of %s", x.directory)
	children, err := CheckViaSubprocess(x.directory)
	verboseLog("Ended liveness check of %s", x.directory)

	lc := &LivenessCheck{duration: time.Since(r.start).Seconds()}
	if err != nil {
		lc.err = true
		log.Printf("Error: checker subprocess for %s failed: (%T) %s", x.directory, err, err)
	} else {
		if strings.HasSuffix(x.directory, "/") {
			lc.children = children
		}
		lc.live = true
	}
	r.result = lc

	x.mu.Lock()
	x.running = nil
	timedOut := r.timedOut
	x.mu.Unlock()
	if timedOut {
		log.Printf("Check of %s returned after %s", x.directory, time.Since(r.start).Round(100*time.Millisecond))
	}
	close(r.done)
}
