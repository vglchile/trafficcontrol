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
// (or none, if empty) and a records.config Parameter.
func getRecordsFile(t *testing.T, fileName string, atsVersion string) (string, string) {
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
	text, contentType, _, _, err := GetConfigFile(toData, atscfg.CfgMeta{Name: fileName, Path: "/opt/trafficserver/etc/trafficserver"}, "myhdr", config.Cfg{NoOutgoingIP: true})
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
