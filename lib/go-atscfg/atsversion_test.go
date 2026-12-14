package atscfg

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
	"strings"
	"testing"

	"github.com/apache/trafficcontrol/lib/go-tc"
	"github.com/apache/trafficcontrol/lib/go-util"
)

func makeATSVersionParams(version string) []tc.Parameter {
	if version == "" {
		return nil
	}
	return []tc.Parameter{{Name: "trafficserver", ConfigFile: "package", Value: version, Profiles: []byte(`["myProfile"]`)}}
}

func TestATSMajorVersionWithInstalled(t *testing.T) {
	tests := []struct {
		name         string
		paramVersion string
		installed    int
		expected     int
		expectedWarn bool
	}{
		// The installed ATS decides, whatever the Profile says, and a difference is warned about.
		{"installed 10, no Parameter", "", 10, 10, true},
		{"installed 10, Parameter 9", "9.1.4", 10, 10, true},
		{"installed 10, Parameter 7", "7.1.2", 10, 10, true},
		{"installed 11, Parameter 10", "10.2.1", 11, 11, true},
		{"installed 9, Parameter 10", "10.2.1", 9, 9, true},
		{"installed 9, no Parameter", "", 9, 9, true},
		{"installed 9, Parameter 7", "7.1.2", 9, 9, true},
		{"installed 8, Parameter 9", "9.1.4", 8, 8, true},

		// The installed ATS and the Profile agree.
		{"installed 10, Parameter 10", "10.2.1", 10, 10, false},
		{"installed 9, Parameter 9", "9.1.4", 9, 9, false},

		// The installed ATS isn't known, so the Parameter decides, as it always has.
		{"unknown installed, Parameter 9", "9.1.4", 0, 9, false},
		{"unknown installed, Parameter 10", "10.2.1", 0, 10, false},
		{"unknown installed, no Parameter", "", 0, 5, false},
	}
	for _, test := range tests {
		actual, warnings := ATSMajorVersionWithInstalled(makeATSVersionParams(test.paramVersion), test.installed)
		if actual != test.expected {
			t.Errorf("%v: expected ATS %v, actual %v", test.name, test.expected, actual)
		}
		warned := false
		for _, warning := range warnings {
			if strings.Contains(warning, "is installed, generating the ATS") {
				warned = true
			}
		}
		if warned != test.expectedWarn {
			t.Errorf("%v: expected a mismatch warning %v, actual %v, warnings: %v", test.name, test.expectedWarn, warned, warnings)
		}
	}
}

func TestMakeLoggingDotYAMLInstalledATS(t *testing.T) {
	server := makeRecordsYAMLTestServer()

	tests := []struct {
		name         string
		paramVersion string
		installed    int
		expectedRoot bool // whether the file has the 'logging:' root node, which ATS 9 and later use
		expectedWarn bool // whether the installed ATS and the Parameter differ
	}{
		{"installed 10, no Parameter", "", 10, true, true},
		{"installed 10, Parameter 9", "9.1.4", 10, true, true},
		{"installed 10, Parameter 10", "10.2.1", 10, true, false},
		{"installed 9, no Parameter", "", 9, true, true},
		{"installed 9, Parameter 8", "8.1.0", 9, true, true},
		{"installed 9, Parameter 10", "10.2.1", 9, true, true},
		{"installed 9, Parameter 9", "9.1.4", 9, true, false},
		{"installed 8, Parameter 9", "9.1.4", 8, false, true},

		// The installed ATS isn't known: the Parameter decides.
		{"Parameter 9, unknown installed", "9.1.4", 0, true, false},
		{"Parameter 8, unknown installed", "8.1.0", 0, false, false},
		{"no Parameter, unknown installed", "", 0, false, false},
	}
	for _, test := range tests {
		opts := &LoggingDotYAMLOpts{HdrComment: "hdr", InstalledATSMajorVersion: test.installed}
		cfg, err := MakeLoggingDotYAML(server, makeATSVersionParams(test.paramVersion), opts)
		if err != nil {
			t.Fatalf("%v: %v", test.name, err)
		}
		if actual := strings.Contains(cfg.Text, "\nlogging:"); actual != test.expectedRoot {
			t.Errorf("%v: expected the logging root node %v, actual %v: %v", test.name, test.expectedRoot, actual, cfg.Text)
		}
		warned := false
		for _, warning := range cfg.Warnings {
			if strings.Contains(warning, "is installed, generating the ATS") {
				warned = true
			}
		}
		if warned != test.expectedWarn {
			t.Errorf("%v: expected a mismatch warning %v, actual %v, warnings: %v", test.name, test.expectedWarn, warned, cfg.Warnings)
		}
	}
}

func TestMakeConfigFilesListRequiredFilesInstalledATS(t *testing.T) {
	server := &Server{}
	server.CachegroupID = util.IntPtr(42)
	server.Cachegroup = util.StrPtr("cg0")
	server.CDNName = util.StrPtr("mycdn")
	server.CDNID = util.IntPtr(43)
	server.DomainName = util.StrPtr("myserverdomain.invalid")
	server.HostName = util.StrPtr("myserver")
	server.HTTPSPort = util.IntPtr(443)
	server.ID = util.IntPtr(44)
	setIP(server, "192.168.2.9")
	server.ProfileID = util.IntPtr(46)
	server.Profile = util.StrPtr("myserverprofile")
	server.TCPPort = util.IntPtr(80)
	server.Type = "EDGE"

	makeList := func(paramVersion string, installed int) (map[string]struct{}, []string) {
		t.Helper()
		files, warnings, err := MakeConfigFilesList("/etc/foo/trafficserver", server, makeATSVersionParams(paramVersion), nil, nil, nil, nil, nil, &ConfigFilesListOpts{InstalledATSMajorVersion: installed})
		if err != nil {
			t.Fatalf("MakeConfigFilesList: %v", err)
		}
		names := map[string]struct{}{}
		for _, f := range files {
			names[f.Name] = struct{}{}
		}
		return names, warnings
	}

	// ATS 10 files, ATS 9 files, and ATS 8 files, which the installed ATS decides, whatever the Profile says.
	tests := []struct {
		name         string
		paramVersion string
		installed    int
		expected     []string
		unexpected   []string
		expectedWarn bool
	}{
		{"installed 10, no Parameter", "", 10, []string{"sni.yaml", "ip_allow.yaml", "records.yaml"}, []string{"ssl_server_name.yaml", "ip_allow.config", "records.config"}, true},
		{"installed 10, Parameter 7", "7.1.2", 10, []string{"sni.yaml", "ip_allow.yaml", "records.yaml"}, []string{"ssl_server_name.yaml", "ip_allow.config", "records.config"}, true},
		{"installed 9, no Parameter", "", 9, []string{"sni.yaml", "ip_allow.yaml", "records.config"}, []string{"ssl_server_name.yaml", "ip_allow.config", "records.yaml"}, true},
		{"installed 9, Parameter 10", "10.2.1", 9, []string{"sni.yaml", "ip_allow.yaml", "records.config"}, []string{"ssl_server_name.yaml", "ip_allow.config", "records.yaml"}, true},
		{"installed 8, Parameter 9", "9.1.4", 8, []string{"ssl_server_name.yaml", "ip_allow.config", "records.config"}, []string{"sni.yaml", "ip_allow.yaml", "records.yaml"}, true},

		// no difference, or not known: the Parameter decides, as it always has
		{"installed 9, Parameter 9", "9.1.4", 9, []string{"sni.yaml", "ip_allow.yaml", "records.config"}, []string{"ssl_server_name.yaml", "ip_allow.config", "records.yaml"}, false},
		{"unknown installed, no Parameter", "", 0, []string{"ssl_server_name.yaml", "ip_allow.config", "records.config"}, []string{"sni.yaml", "ip_allow.yaml", "records.yaml"}, false},
	}
	for _, test := range tests {
		names, warnings := makeList(test.paramVersion, test.installed)
		for _, expected := range test.expected {
			if _, ok := names[expected]; !ok {
				t.Errorf("%v: expected %v, actual: %v", test.name, expected, names)
			}
		}
		for _, unexpected := range test.unexpected {
			if _, ok := names[unexpected]; ok {
				t.Errorf("%v: expected no %v, actual: %v", test.name, unexpected, names)
			}
		}
		warned := false
		for _, warning := range warnings {
			if strings.Contains(warning, "is installed, generating the ATS") {
				warned = true
			}
		}
		if warned != test.expectedWarn {
			t.Errorf("%v: expected a mismatch warning %v, actual %v, warnings: %v", test.name, test.expectedWarn, warned, warnings)
		}
	}
}
