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
	"errors"
	"strings"
	"testing"
)

func TestParseATSMajorVersion(t *testing.T) {
	tests := []struct {
		text     string
		expected int
		ok       bool
	}{
		{"Traffic Server 10.2.1-0.ed439a00.el8 Dec 13 2026 23:04:29 2895a38ea604\n", 10, true},
		{"Traffic Server 9.1.4-0.5dedafb6.el9 Dec 13 2026 23:04:29 5dedafb63bed", 9, true},
		{"Apache Traffic Server - traffic_server - 9.1.4 - (build # 081010 on Dec 13 2026 at 23:04:29)", 9, true},
		{"Apache Traffic Server - traffic_server - 8.1.0 - (build # 1 on Jan  1 2020 at 01:01:01)", 8, true},
		{"10.2.1", 10, true},
		{"9.1.4_rc0", 9, true},
		{"  9.2.5\n", 9, true},
		{"", 0, false},
		{"package trafficserver is not installed", 0, false},
		{"bash: /opt/trafficserver/bin/traffic_server: No such file or directory", 0, false},
		{"Traffic Server 10.2", 0, false}, // not MAJOR.MINOR.PATCH
		{"0.1.2", 0, false},               // not a real ATS major version
	}
	for _, test := range tests {
		actual, ok := ParseATSMajorVersion(test.text)
		if actual != test.expected || ok != test.ok {
			t.Errorf("ParseATSMajorVersion(%q): expected (%v, %v), actual (%v, %v)", test.text, test.expected, test.ok, actual, ok)
		}
	}
}

// fakeATSVersionAnswer is what a fake command prints and returns.
type fakeATSVersionAnswer struct {
	out string
	err error
}

// fakeATSVersionRunner returns a runner which answers each command by its name, and records the commands run.
func fakeATSVersionRunner(answers map[string]fakeATSVersionAnswer, ran *[]string) atsVersionCmdRunner {
	return func(name string, args ...string) (string, error) {
		*ran = append(*ran, name+" "+strings.Join(args, " "))
		answer, ok := answers[name]
		if !ok {
			return "", errors.New("unexpected command " + name)
		}
		return answer.out, answer.err
	}
}

const (
	testTrafficServerCmd = "/opt/trafficserver/bin/traffic_server -V"
	testRPMCmd           = "rpm -q --qf %{VERSION} trafficserver"
)

func TestDetectInstalledATSMajorVersion(t *testing.T) {
	notFound := errors.New("no such file")
	exit1 := errors.New("exit status 1")
	const tsBin = "/opt/trafficserver/bin/traffic_server"

	tests := []struct {
		name        string
		tsHome      string
		answers     map[string]fakeATSVersionAnswer
		expected    int
		expectErr   bool
		expectedRan []string
	}{
		{
			name:        "traffic_server ATS 10",
			tsHome:      "/opt/trafficserver",
			answers:     map[string]fakeATSVersionAnswer{tsBin: {out: "Traffic Server 10.2.1-0.ed439a00.el8 Dec 13 2026\n"}},
			expected:    10,
			expectedRan: []string{testTrafficServerCmd},
		},
		{
			name:        "traffic_server ATS 9",
			tsHome:      "/opt/trafficserver",
			answers:     map[string]fakeATSVersionAnswer{tsBin: {out: "Apache Traffic Server - traffic_server - 9.1.4 - (build # 1)\n"}},
			expected:    9,
			expectedRan: []string{testTrafficServerCmd},
		},
		{
			name:        "traffic_server prints the version but exits non-zero",
			tsHome:      "/opt/trafficserver",
			answers:     map[string]fakeATSVersionAnswer{tsBin: {out: "Traffic Server 10.2.1-0\n", err: exit1}},
			expected:    10,
			expectedRan: []string{testTrafficServerCmd},
		},
		{
			name:        "custom home, falls back to rpm",
			tsHome:      "/srv/ats/",
			answers:     map[string]fakeATSVersionAnswer{"/srv/ats/bin/traffic_server": {err: notFound}, "rpm": {out: "10.2.1"}},
			expected:    10,
			expectedRan: []string{"/srv/ats/bin/traffic_server -V", testRPMCmd},
		},
		{
			name:        "no version in traffic_server output, rpm ATS 9",
			tsHome:      "/opt/trafficserver",
			answers:     map[string]fakeATSVersionAnswer{tsBin: {out: "garbage"}, "rpm": {out: "9.1.4_rc0"}},
			expected:    9,
			expectedRan: []string{testTrafficServerCmd, testRPMCmd},
		},
		{
			name:        "empty home goes straight to rpm",
			tsHome:      "",
			answers:     map[string]fakeATSVersionAnswer{"rpm": {out: "9.2.5"}},
			expected:    9,
			expectedRan: []string{testRPMCmd},
		},
		{
			name:        "not installed",
			tsHome:      "/opt/trafficserver",
			answers:     map[string]fakeATSVersionAnswer{tsBin: {err: notFound}, "rpm": {out: "package trafficserver is not installed", err: exit1}},
			expected:    0,
			expectErr:   true,
			expectedRan: []string{testTrafficServerCmd, testRPMCmd},
		},
	}

	for _, test := range tests {
		ran := []string{}
		actual, err := detectInstalledATSMajorVersion(test.tsHome, fakeATSVersionRunner(test.answers, &ran))
		if test.expectErr != (err != nil) {
			t.Errorf("%v: expected error %v, actual: %v", test.name, test.expectErr, err)
		}
		if actual != test.expected {
			t.Errorf("%v: expected version %v, actual %v", test.name, test.expected, actual)
		}
		if strings.Join(ran, "|") != strings.Join(test.expectedRan, "|") {
			t.Errorf("%v: expected commands %v, actual %v", test.name, test.expectedRan, ran)
		}
	}
}
