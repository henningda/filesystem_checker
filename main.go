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
	"flag"
	"log"
	"time"
)

var webListenAddressFlag = flag.String("web.listen-address", ":10458", "address on which to expose metrics and logs")
var timeoutFlag = flag.Int("check.timeout", 5, "seconds a scrape waits for each check before it reports the path as failed and timed out")
var verboseFlag = flag.Bool("verbose", false, "print liveness check progress on standard error")

func verboseLog(str string, args ...interface{}) {
	if *verboseFlag {
		log.Printf(str, args...)
	}
}

func main() {
	flag.Parse()
	Server(*webListenAddressFlag,
		time.Duration(*timeoutFlag)*time.Second,
		flag.Args(),
	)
}
