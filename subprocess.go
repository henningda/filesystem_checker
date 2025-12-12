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
	"os"
	"strings"
)

func CheckViaSubprocess(path string) (int, error) {
	var err error
	var children int
	if strings.HasSuffix(path, "/") {
		var entries []os.DirEntry
		entries, err = os.ReadDir(path)
		children = len(entries)
	} else {
		_, err = os.ReadFile(path)
	}

	return children, err
}
