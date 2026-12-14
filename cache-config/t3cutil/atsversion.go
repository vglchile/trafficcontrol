package t3cutil

/*
 * Licensed to the Apache Software Foundation (ASF) under one
 * or more contributor license agreements.  See the NOTICE file
 * distributed with this work for additional information
 * regarding copyright ownership.  The ASF licenses this file
 * to you under the Apache License, Version 2.0 (the
 * "License"); you may not use this file except in compliance
 * with the License.  You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied.  See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// atsVersionCmdTimeout is how long to wait for each command used to detect the
// installed ATS version. These commands only print a version and exit.
const atsVersionCmdTimeout = 10 * time.Second

// atsVersionRe matches the first MAJOR.MINOR.PATCH version in a text, e.g. the
// 10.2.1 in "Traffic Server 10.2.1-0.ed439a00.el8 Dec 13 2026", the 9.1.4 in
// "Apache Traffic Server - traffic_server - 9.1.4 - (build # ...)", or an RPM
// version like 9.1.4_rc0.
var atsVersionRe = regexp.MustCompile(`([0-9]+)\.[0-9]+\.[0-9]+`)

// ParseATSMajorVersion returns the major version of the first
// MAJOR.MINOR.PATCH version found in text, and whether one was found.
//
// The text is typically the output of 'traffic_server -V', or of
// 'rpm -q --qf %{VERSION} trafficserver'.
func ParseATSMajorVersion(text string) (int, bool) {
	match := atsVersionRe.FindStringSubmatch(text)
	if match == nil {
		return 0, false
	}
	major, err := strconv.Atoi(match[1])
	if err != nil || major < 1 {
		return 0, false
	}
	return major, true
}

// DetectInstalledATSMajorVersion returns the major version of the ATS
// installed on this host, or 0 and an error if it could not be determined.
//
// It runs <tsHome>/bin/traffic_server -V, which works however ATS was
// installed, and if that fails, asks the RPM database about the 'trafficserver'
// package.
//
// An error means the version is unknown, not that anything is wrong: t3c can
// run on a host without ATS, or generate files for another host, and then it
// relies on the Profile's 'package' 'trafficserver' Parameter alone.
func DetectInstalledATSMajorVersion(tsHome string) (int, error) {
	return detectInstalledATSMajorVersion(tsHome, runATSVersionCmd)
}

// atsVersionCmdRunner runs a command and returns its combined output.
type atsVersionCmdRunner func(name string, args ...string) (string, error)

func runATSVersionCmd(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), atsVersionCmdTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

func detectInstalledATSMajorVersion(tsHome string, run atsVersionCmdRunner) (int, error) {
	errStrs := []string{}

	if tsHome != "" {
		trafficServer := filepath.Join(tsHome, "bin", "traffic_server")
		out, err := run(trafficServer, "-V")
		// Use the output even if the exit code is non-zero: only the version text matters.
		if major, ok := ParseATSMajorVersion(out); ok {
			return major, nil
		}
		if err != nil {
			errStrs = append(errStrs, trafficServer+" -V: "+err.Error())
		} else {
			errStrs = append(errStrs, trafficServer+" -V: no version in output '"+strings.TrimSpace(out)+"'")
		}
	}

	out, err := run("rpm", "-q", "--qf", "%{VERSION}", "trafficserver")
	if major, ok := ParseATSMajorVersion(out); ok {
		return major, nil
	}
	if err != nil {
		errStrs = append(errStrs, "rpm -q trafficserver: "+err.Error())
	} else {
		errStrs = append(errStrs, "rpm -q trafficserver: no version in output '"+strings.TrimSpace(out)+"'")
	}

	return 0, errors.New("could not determine the installed ATS version: " + strings.Join(errStrs, "; "))
}
