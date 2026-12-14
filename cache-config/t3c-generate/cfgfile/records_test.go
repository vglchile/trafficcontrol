package cfgfile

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

	"github.com/apache/trafficcontrol/cache-config/t3c-generate/config"
	"github.com/apache/trafficcontrol/lib/go-atscfg"
	"github.com/apache/trafficcontrol/lib/go-tc"
)

// getRecordsFile gets the given file, for a server whose Profile has the given ATS version
// (or none, if empty) and a records.config Parameter. The installed ATS version is unknown.
func getRecordsFile(t *testing.T, fileName string, atsVersion string) (string, string) {
	t.Helper()
	return getRecordsFileInstalled(t, fileName, atsVersion, 0)
}

// getRecordsFileInstalled is like getRecordsFile, but with the given major version of the installed ATS,
// or 0 if unknown.
func getRecordsFileInstalled(t *testing.T, fileName string, atsVersion string, installedATSMajorVersion int) (string, string) {
	t.Helper()
	toData := MakeFakeTOData()
	profile := "serverProfile"
	toData.Server.Profile = &profile
	toData.ServerParams = append(toData.ServerParams, tc.Parameter{
		ConfigFile: atscfg.RecordsFileName,
		Name:       "CONFIG proxy.config.http.connect.dead.policy",
		Value:      "INT 1",
		Profiles:   []byte(`["` + profile + `"]`),
	})
	if atsVersion != "" {
		toData.ServerParams = append(toData.ServerParams, tc.Parameter{
			ConfigFile: "package",
			Name:       "trafficserver",
			Value:      atsVersion,
			Profiles:   []byte(`["` + profile + `"]`),
		})
	}
	text, contentType, _, _, err := GetConfigFile(toData, atscfg.CfgMeta{Name: fileName, Path: "/opt/trafficserver/etc/trafficserver"}, "myhdr", config.Cfg{NoOutgoingIP: true, InstalledATSMajorVersion: installedATSMajorVersion})
	if err != nil {
		t.Fatal(err)
	}
	return text, contentType
}

func TestGetConfigFileRecordsATS10UsesYAML(t *testing.T) {
	for _, version := range []string{"10.2.1-0.ed439a00.el9", "10.0.0", "11.0.0"} {
		text, contentType := getRecordsFile(t, "records.yaml", version)
		if !strings.Contains(text, "records:\n") || !strings.Contains(text, "down:\n") {
			t.Errorf("ATS %v: expected records.yaml YAML with the renamed record, actual: %q", version, text)
		}
		if strings.Contains(text, "CONFIG proxy.config") {
			t.Errorf("ATS %v: expected no records.config syntax in records.yaml, actual: %q", version, text)
		}
		if contentType != atscfg.ContentTypeRecordsDotYAML {
			t.Errorf("ATS %v: expected content type %q, actual %q", version, atscfg.ContentTypeRecordsDotYAML, contentType)
		}
	}
}

func TestGetConfigFileRecordsATS9UsesRecordsDotConfig(t *testing.T) {
	for _, version := range []string{"9.1.4-0.el8", "9.2.5", "7.1.2", ""} {
		text, contentType := getRecordsFile(t, "records.config", version)
		// Not mapped: records.config is generated exactly as before.
		if !strings.Contains(text, "CONFIG proxy.config.http.connect.dead.policy INT 1\n") {
			t.Errorf("ATS '%v': expected unmodified records.config text, actual: %q", version, text)
		}
		if strings.Contains(text, "records:") {
			t.Errorf("ATS '%v': expected no YAML in records.config, actual: %q", version, text)
		}
		if contentType != atscfg.ContentTypeRecordsDotConfig {
			t.Errorf("ATS '%v': expected content type %q, actual %q", version, atscfg.ContentTypeRecordsDotConfig, contentType)
		}
	}
}

// TestGetConfigFileRecordsYAMLBeforeATS10 tests that, as before records.yaml existed, it is not a file we
// generate for an ATS before 10, and in particular never writes records.config content to it.
func TestGetConfigFileRecordsYAMLBeforeATS10(t *testing.T) {
	text, _ := getRecordsFile(t, "records.yaml", "9.1.4-0.el8")
	if strings.Contains(text, "CONFIG proxy.config") || strings.Contains(text, "records:") {
		t.Errorf("expected records.yaml for ATS 9 to not be generated from the records.config Parameters, actual: %q", text)
	}
}

// TestGetConfigFileRecordsInstalledATS tests the installed ATS decides the records file, in both directions,
// over the Profile Parameter.
func TestGetConfigFileRecordsInstalledATS(t *testing.T) {
	tests := []struct {
		name         string
		fileName     string
		paramVersion string
		installed    int
		expectedYAML bool
	}{
		{"installed 10, no Parameter", "records.yaml", "", 10, true},
		{"installed 10, Parameter 9", "records.yaml", "9.1.4-0.el8", 10, true},
		{"installed 10, Parameter 10", "records.yaml", "10.2.1", 10, true},
		{"installed 9, Parameter 10", "records.config", "10.2.1", 9, false},
		{"installed 9, no Parameter", "records.config", "", 9, false},
		{"installed 9, Parameter 9", "records.config", "9.1.4-0.el8", 9, false},
	}
	for _, test := range tests {
		text, _ := getRecordsFileInstalled(t, test.fileName, test.paramVersion, test.installed)
		isYAML := strings.Contains(text, "records:\n") && !strings.Contains(text, "CONFIG proxy.config")
		isConfig := strings.Contains(text, "CONFIG proxy.config.http.connect.dead.policy INT 1\n")
		if test.expectedYAML && !isYAML {
			t.Errorf("%v: expected records.yaml YAML, actual: %q", test.name, text)
		}
		if !test.expectedYAML && !isConfig {
			t.Errorf("%v: expected unmodified records.config text, actual: %q", test.name, text)
		}
	}
}

// TestGetConfigFileRecordsYAMLInstalledATS9 tests that records.yaml, requested for a host with ATS 9 installed, is
// not generated from the records.config Parameters, even if the Profile Parameter says ATS 10.
func TestGetConfigFileRecordsYAMLInstalledATS9(t *testing.T) {
	text, _ := getRecordsFileInstalled(t, "records.yaml", "10.2.1", 9)
	if strings.Contains(text, "CONFIG proxy.config") || strings.Contains(text, "records:") {
		t.Errorf("expected records.yaml for an installed ATS 9 to not be generated, actual: %q", text)
	}
}

// TestGetAllConfigsRecordsFileInstalledATS tests that for the whole list of files, only the records file the installed
// ATS reads is generated, whatever the Profile Parameter says (the fake server Profile has no ATS version Parameter).
func TestGetAllConfigsRecordsFileInstalledATS(t *testing.T) {
	tests := []struct {
		installed       int
		expectedFile    string
		unexpectedFile  string
		paramATSVersion string
	}{
		{10, "records.yaml", "records.config", ""},
		{10, "records.yaml", "records.config", "9.1.4"},
		{9, "records.config", "records.yaml", ""},
		{9, "records.config", "records.yaml", "10.2.1"},
		{0, "records.config", "records.yaml", ""},
		{0, "records.yaml", "records.config", "10.2.1"},
	}
	for _, test := range tests {
		toData := MakeFakeTOData()
		if test.paramATSVersion != "" {
			profile := "serverProfile"
			toData.Server.Profile = &profile
			toData.ServerParams = append(toData.ServerParams, tc.Parameter{
				ConfigFile: "package",
				Name:       "trafficserver",
				Value:      test.paramATSVersion,
				Profiles:   []byte(`["` + profile + `"]`),
			})
		}
		cfg := config.Cfg{Dir: "/opt/trafficserver/etc/trafficserver", InstalledATSMajorVersion: test.installed}
		configs, err := GetAllConfigs(toData, cfg)
		if err != nil {
			t.Fatalf("installed %v Parameter '%v': getting configs: %v", test.installed, test.paramATSVersion, err)
		}
		names := map[string]string{}
		for _, file := range configs {
			names[file.Name] = file.Path
		}
		if _, ok := names[test.expectedFile]; !ok {
			t.Errorf("installed %v Parameter '%v': expected %v to be generated, actual files: %v", test.installed, test.paramATSVersion, test.expectedFile, names)
		}
		if _, ok := names[test.unexpectedFile]; ok {
			t.Errorf("installed %v Parameter '%v': expected %v to not be generated, actual files: %v", test.installed, test.paramATSVersion, test.unexpectedFile, names)
		}
	}
}
