package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCheckDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lc := NewFilesystemChecker(dir + "/").Check(time.Second)()
	if !lc.live || lc.err || lc.timedOut || lc.children != 3 {
		t.Fatalf("got %+v, want live with 3 children", *lc)
	}
}

func TestCheckMissingPath(t *testing.T) {
	lc := NewFilesystemChecker(filepath.Join(t.TempDir(), "missing") + "/").Check(time.Second)()
	if lc.live || !lc.err || lc.timedOut {
		t.Fatalf("got %+v, want an error that did not time out", *lc)
	}
}

// A FIFO with no writer makes the read block in open(), like a hung mount.
func TestHungCheckTimesOutAndIsNotStartedAgain(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "hang")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	x := NewFilesystemChecker(fifo)
	timeout := 200 * time.Millisecond

	before := runtime.NumGoroutine()
	for i := 0; i < 5; i++ {
		start := time.Now()
		lc := x.Check(timeout)()
		took := time.Since(start)
		if !lc.err || !lc.timedOut || lc.live {
			t.Fatalf("scrape %d: got %+v, want failed and timed out", i, *lc)
		}
		if took > timeout+300*time.Millisecond {
			t.Fatalf("scrape %d waited %s, want about %s", i, took, timeout)
		}
		if i > 0 && lc.duration < float64(i)*timeout.Seconds() {
			t.Fatalf("scrape %d: duration %.2f s does not count from the first check", i, lc.duration)
		}
	}
	// One check of the path is still blocked; the later scrapes joined it.
	if extra := runtime.NumGoroutine() - before; extra != 1 {
		t.Fatalf("%d goroutines left behind, want 1", extra)
	}

	// Let the hung check return: its result is live, and the checker is free
	// to start a new check at the next scrape.
	x.mu.Lock()
	r := x.running
	x.mu.Unlock()
	if r == nil {
		t.Fatal("no check is running")
	}
	w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("x"))
	w.Close()
	select {
	case <-r.done:
	case <-time.After(2 * time.Second):
		t.Fatal("the check did not return after the FIFO was written")
	}
	if !r.result.live || r.result.err || r.result.timedOut {
		t.Fatalf("got %+v, want live", *r.result)
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.running != nil {
		t.Fatal("the checker still holds the finished check")
	}
}

// A scrape waits for its paths in order. When a hung path comes first, the
// time limit of the paths after it has run out too by the time the scrape gets
// to them, but their checks returned long before: they must not be reported as
// timed out. (On ho06-wb-004 the hung r_geoarchive made u_draugen,
// w_kristiansund and z_coabis_datastore, which come after it, time out at
// random.)
func TestPathsAfterAHungPathAreNotTimedOut(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "hang")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	paths := []string{fifo}
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		p := filepath.Join(dir, name)
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p+"/")
	}
	h := &metricsHandler{timeout: 50 * time.Millisecond}
	for _, p := range paths {
		h.checkers = append(h.checkers, NewFilesystemChecker(p))
	}

	for scrape := 0; scrape < 20; scrape++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
		body := rec.Body.String()
		for _, p := range paths {
			want := 0.0
			if p == fifo {
				want = 1
			}
			line := fmt.Sprintf("filesystem_checker_timed_out {mountpoint=%q} %f\n", p, want)
			if !strings.Contains(body, line) {
				t.Fatalf("scrape %d: want %q in:\n%s", scrape, line, body)
			}
		}
	}
}
