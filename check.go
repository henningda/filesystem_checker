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
	"time"
)

// FilesystemChecker holds the data of the filesystem to be checked
// and loads it with the functionality necessary to run a check.
type FilesystemChecker struct {
	directory string
}

// LivenessCheck is the result that Check() returns.
type LivenessCheck struct {
	err      bool
	live     bool
	children int
	duration float64
}

// Check runs an asynchronous check on a FilesystemChecker.
func (x *FilesystemChecker) Check(timeout time.Duration) func() *LivenessCheck {
	doneChan := make(chan *LivenessCheck)

	start := time.Now()
	lc := &LivenessCheck{}

	go func() {
		verboseLog("Starting liveness check of %s", x.directory)
		children, err := CheckViaSubprocess(x.directory)
		verboseLog("Ended liveness check of %s", x.directory)
		lc.duration = float64(time.Since(start)) / 1000000000
		if err != nil {
			lc.err = true
			log.Printf("Error: checker subprocess for %s failed: (%T) %s", x.directory, err, err)
		} else {
			if strings.HasSuffix(x.directory, "/") {
				lc.children = children
			}
			lc.live = true
		}
		doneChan <- lc
	}()

	return func() *LivenessCheck {
		return <-doneChan
	}
}
