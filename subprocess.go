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
	"io/ioutil"
	"os"
	"strings"
	"syscall"
)

func CheckViaSubprocess(path string) error {
	var err error
	if strings.HasSuffix(path, "/") {
		_, err = ioutil.ReadDir(path)
	} else {
		_, err = ioutil.ReadFile(path)
	}

	if err != nil {
		if os.IsPermission(err) {
			// Permission denied indicates the file system is alive.
			// We return zero, as if the check had passed.
			return nil
		} else if serr, ok := err.(*os.SyscallError); ok && (serr.Err == syscall.ENOTDIR) {
			// Is not a directory indicates the file system is alive
			// We return zero, as if the check had passed.
			return nil
		}

		return err
	}

	return nil
}
