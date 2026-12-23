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
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

type metricsElement struct {
	Name       string
	Mountpoint string
	Value      float64
}

func (m metricsElement) String() string {
	mt := strings.ReplaceAll(
		strings.ReplaceAll(
			strings.ReplaceAll(m.Mountpoint, "\\", "\\\\"),
			"\n", "\\n"), "\"", "\\\"")
	return fmt.Sprintf("%s {mountpoint=\"%s\"} %f\n", m.Name, mt, m.Value)
}

func boolToFloat(b bool) float64 {
	if b {
		return 1.0
	}
	return 0.0
}

type metricsHandler struct {
	timeout  time.Duration
	checkers []*FilesystemChecker
}

func (m *metricsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Start all checks first, so that they run at the same time and the
	// scrape waits for at most one timeout in all.
	waits := make([]func() *LivenessCheck, len(m.checkers))
	for i, fs := range m.checkers {
		waits[i] = fs.Check(m.timeout)
	}
	for i, fs := range m.checkers {
		check := waits[i]()

		elements := []*metricsElement{
			{"filesystem_checker_error", fs.directory, boolToFloat(check.err)},
			{"filesystem_checker_live", fs.directory, boolToFloat(check.live)},
			{"filesystem_checker_timed_out", fs.directory, boolToFloat(check.timedOut)},
			{"filesystem_checker_scan_duration_seconds", fs.directory, check.duration},
		}

		if strings.HasSuffix(fs.directory, "/") {
			elements = append(elements, &metricsElement{"filesystem_checker_children", fs.directory, float64(check.children)})
		}

		for _, elm := range elements {
			_, err := fmt.Fprintf(w, "%s", elm)
			if err != nil {
				log.Printf("Error: failed writing response")
			}
		}
	}
}

func Server(listenAddr string, collectTimeout time.Duration, directories []string) {
	log.Printf("Serving status and metrics on address %s", listenAddr)
	srv := &http.Server{
		Addr:           listenAddr,
		ReadTimeout:    5 * time.Second,
		WriteTimeout:   (5 * time.Second) + collectTimeout,
		MaxHeaderBytes: 4096,
	}
	checkers := make([]*FilesystemChecker, len(directories))
	for i, d := range directories {
		checkers[i] = NewFilesystemChecker(d)
	}
	http.Handle("/metrics", &metricsHandler{collectTimeout, checkers})

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, err := w.Write([]byte(`<html>
  <head><title>filesystem checker exporter</title></head>
  <body>
    <H1>filesystem checker exporter</H1>
    <p><a href="/metrics">Metrics</a></p>
  </body>
</html>`))
		if err != nil {
			log.Printf("Error: failed writing body response")
		}
	})

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Panic(err)
	}
}
