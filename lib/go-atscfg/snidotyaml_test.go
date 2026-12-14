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

	"gopkg.in/yaml.v2"
)

// makeSNITestCfg makes the sni.yaml of a server with one HTTPS delivery service, which has the given TLS versions
// and, if enableH2, an enable_h2 Parameter, for the given ATS major version.
func makeSNITestCfg(t *testing.T, tlsVersions []string, enableH2 bool, atsMajorVersion int) Cfg {
	t.Helper()
	opts := &SNIDotYAMLOpts{VerboseComments: false, HdrComment: "myHeaderComment", ATSMajorVersion: atsMajorVersion}

	ds0 := makeParentDS()
	ds0Type := tc.DSTypeHTTP
	ds0.Type = &ds0Type
	ds0.Protocol = util.IntPtr(int(tc.DSProtocolHTTPAndHTTPS))
	ds0.ProfileName = util.StrPtr("ds0profile")
	ds0.QStringIgnore = util.IntPtr(int(tc.QStringIgnoreUseInCacheKeyAndPassUp))
	ds0.OrgServerFQDN = util.StrPtr("http://ds0.example.net")
	ds0.TLSVersions = tlsVersions
	dses := []DeliveryService{*ds0}

	enableH2Str := "false"
	if enableH2 {
		enableH2Str = "true"
	}
	parentConfigParams := []tc.Parameter{
		tc.Parameter{
			Name:       ParentConfigParamQStringHandling,
			ConfigFile: "parent.config",
			Value:      "myQStringHandlingParam",
			Profiles:   []byte(`["serverprofile"]`),
		},
		tc.Parameter{
			Name:       ParentConfigParamAlgorithm,
			ConfigFile: "parent.config",
			Value:      tc.AlgorithmConsistentHash,
			Profiles:   []byte(`["serverprofile"]`),
		},
		tc.Parameter{
			Name:       ParentConfigParamQString,
			ConfigFile: "parent.config",
			Value:      "myQstringParam",
			Profiles:   []byte(`["serverprofile"]`),
		},
		tc.Parameter{
			Name:       SSLServerNameYAMLParamEnableH2,
			ConfigFile: "parent.config",
			Value:      enableH2Str,
			Profiles:   []byte(`["ds0profile"]`),
		},
	}

	server := makeTestParentServer()

	mid0 := makeTestParentServer()
	mid0.Cachegroup = util.StrPtr("midCG")
	mid0.HostName = util.StrPtr("mymid0")
	mid0.ID = util.IntPtr(45)
	setIP(mid0, "192.168.2.2")

	eCG := &tc.CacheGroupNullable{}
	eCG.Name = server.Cachegroup
	eCG.ID = server.CachegroupID
	eCG.ParentName = mid0.Cachegroup
	eCG.ParentCachegroupID = mid0.CachegroupID
	eCGType := tc.CacheGroupEdgeTypeName
	eCG.Type = &eCGType

	mCG := &tc.CacheGroupNullable{}
	mCG.Name = mid0.Cachegroup
	mCG.ID = mid0.CachegroupID
	mCGType := tc.CacheGroupMidTypeName
	mCG.Type = &mCGType

	dss := []DeliveryServiceServer{
		DeliveryServiceServer{
			Server:          *server.ID,
			DeliveryService: *ds0.ID,
		},
	}
	cdn := &tc.CDN{
		DomainName: "cdndomain.example",
		Name:       "my-cdn-name",
	}
	dsr := []tc.DeliveryServiceRegexes{
		tc.DeliveryServiceRegexes{
			DSName: *ds0.XMLID,
			Regexes: []tc.DeliveryServiceRegex{
				tc.DeliveryServiceRegex{
					Type:      string(tc.DSMatchTypeHostRegex),
					SetNumber: 0,
					Pattern:   `.*\.ds0\..*`,
				},
			},
		},
	}

	cfg, err := MakeSNIDotYAML(server, dses, dss, dsr, parentConfigParams, cdn, []tc.Topology{}, []tc.CacheGroupNullable{*eCG, *mCG}, map[int]map[ServerCapability]struct{}{}, map[int]map[ServerCapability]struct{}{}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// parseSNITestCfg returns the only entry of the sni: list of the sni.yaml text.
func parseSNITestCfg(t *testing.T, cfg Cfg) map[string]interface{} {
	t.Helper()
	doc := map[string][]map[string]interface{}{}
	if err := yaml.Unmarshal([]byte(cfg.Text), &doc); err != nil {
		t.Fatalf("sni.yaml is not valid YAML: %v\n%v", err, cfg.Text)
	}
	if len(doc["sni"]) != 1 {
		t.Fatalf("expected one sni entry, actual: %v warnings: %v", cfg.Text, cfg.Warnings)
	}
	return doc["sni"][0]
}

// TestMakeSNIDotYAMLBeforeATS10 tests that sni.yaml is generated as it always was for ATS 9 and earlier, and when
// the ATS version isn't known.
func TestMakeSNIDotYAMLBeforeATS10(t *testing.T) {
	for _, atsMajorVersion := range []int{0, 7, 8, 9} {
		for _, enableH2 := range []bool{true, false} {
			cfg := makeSNITestCfg(t, []string{"1.1", "1.2"}, enableH2, atsMajorVersion)
			entry := parseSNITestCfg(t, cfg)

			if entry["fqdn"] != "myserver.ds0.cdndomain.example" {
				t.Errorf("ATS %v: expected the ds0 fqdn, actual: %v", atsMajorVersion, cfg.Text)
			}
			if entry["disable_h2"] != !enableH2 {
				t.Errorf("ATS %v enableH2 %v: expected disable_h2 %v, actual: %v", atsMajorVersion, enableH2, !enableH2, cfg.Text)
			}
			if versions, ok := entry["valid_tls_versions_in"].([]interface{}); !ok || len(versions) != 2 || versions[0] != "TLSv1_1" || versions[1] != "TLSv1_2" {
				t.Errorf("ATS %v: expected valid_tls_versions_in [TLSv1_1, TLSv1_2], actual: %v", atsMajorVersion, cfg.Text)
			}
			for _, key := range []string{"http2", "valid_tls_version_min_in", "valid_tls_version_max_in"} {
				if _, ok := entry[key]; ok {
					t.Errorf("ATS %v: expected no ATS 10 key '%v', actual: %v", atsMajorVersion, key, cfg.Text)
				}
			}
		}
	}
}

// TestMakeSNIDotYAMLATS10 tests that ATS 10 and later get the sni.yaml keys ATS 10 reads, and not the removed disable_h2
// or the deprecated valid_tls_versions_in.
func TestMakeSNIDotYAMLATS10(t *testing.T) {
	for _, atsMajorVersion := range []int{10, 11} {
		for _, enableH2 := range []bool{true, false} {
			cfg := makeSNITestCfg(t, []string{"1.1", "1.2"}, enableH2, atsMajorVersion)
			entry := parseSNITestCfg(t, cfg)

			if entry["fqdn"] != "myserver.ds0.cdndomain.example" {
				t.Errorf("ATS %v: expected the ds0 fqdn, actual: %v", atsMajorVersion, cfg.Text)
			}
			// 'on' and 'off' are booleans in YAML.
			if entry["http2"] != enableH2 {
				t.Errorf("ATS %v enableH2 %v: expected http2 %v, actual: %v", atsMajorVersion, enableH2, enableH2, cfg.Text)
			}
			if entry["valid_tls_version_min_in"] != "TLSv1_1" || entry["valid_tls_version_max_in"] != "TLSv1_2" {
				t.Errorf("ATS %v: expected TLS versions TLSv1_1 to TLSv1_2, actual: %v", atsMajorVersion, cfg.Text)
			}
			for _, key := range []string{"disable_h2", "valid_tls_versions_in"} {
				if _, ok := entry[key]; ok {
					t.Errorf("ATS %v: expected no '%v', which ATS 10 removed or deprecated, actual: %v", atsMajorVersion, key, cfg.Text)
				}
			}
			if !strings.Contains(cfg.Text, "http2: "+onOff(enableH2)) {
				t.Errorf("ATS %v: expected 'http2: %v' as the ATS 10 docs write it, actual: %v", atsMajorVersion, onOff(enableH2), cfg.Text)
			}
		}
	}
}

func TestMakeSNIDotYAMLATS10TLSVersions(t *testing.T) {
	tests := []struct {
		name         string
		tlsVersions  []string
		expectedMin  string
		expectedMax  string
		expectedList []string // the deprecated list, if the versions can't be a minimum and a maximum
	}{
		{"one version", []string{"1.3"}, "TLSv1_3", "TLSv1_3", nil},
		{"two versions", []string{"1.1", "1.2"}, "TLSv1_1", "TLSv1_2", nil},
		{"unordered versions", []string{"1.2", "1.1"}, "TLSv1_1", "TLSv1_2", nil},
		{"duplicate versions", []string{"1.2", "1.2", "1.3"}, "TLSv1_2", "TLSv1_3", nil},
		{"all versions", []string{"1.0", "1.1", "1.2", "1.3"}, "TLSv1", "TLSv1_3", nil},
		{"versions with a gap", []string{"1.1", "1.3"}, "", "", []string{"TLSv1_1", "TLSv1_3"}},
	}
	for _, test := range tests {
		cfg := makeSNITestCfg(t, test.tlsVersions, true, 10)
		entry := parseSNITestCfg(t, cfg)

		if test.expectedList == nil {
			if entry["valid_tls_version_min_in"] != test.expectedMin || entry["valid_tls_version_max_in"] != test.expectedMax {
				t.Errorf("%v: expected min %v max %v, actual: %v", test.name, test.expectedMin, test.expectedMax, cfg.Text)
			}
			if _, ok := entry["valid_tls_versions_in"]; ok {
				t.Errorf("%v: expected no deprecated valid_tls_versions_in, actual: %v", test.name, cfg.Text)
			}
			continue
		}

		// A minimum and a maximum would also allow TLS 1.2, which was not asked for.
		versions, ok := entry["valid_tls_versions_in"].([]interface{})
		if !ok || len(versions) != len(test.expectedList) {
			t.Errorf("%v: expected valid_tls_versions_in %v, actual: %v", test.name, test.expectedList, cfg.Text)
			continue
		}
		for i := range test.expectedList {
			if versions[i] != test.expectedList[i] {
				t.Errorf("%v: expected valid_tls_versions_in %v, actual: %v", test.name, test.expectedList, cfg.Text)
			}
		}
		if _, ok := entry["valid_tls_version_min_in"]; ok {
			t.Errorf("%v: expected no min and max, which would allow TLS 1.2, actual: %v", test.name, cfg.Text)
		}
		warned := false
		for _, warning := range cfg.Warnings {
			if strings.Contains(warning, "aren't consecutive") {
				warned = true
			}
		}
		if !warned {
			t.Errorf("%v: expected a warning about the TLS versions, actual warnings: %v", test.name, cfg.Warnings)
		}
	}
}

func TestMakeSNIDotYAMLTLSVersionsATS10(t *testing.T) {
	tests := []struct {
		name     string
		versions []TLSVersion
		expected string
		warn     bool
	}{
		{"one", []TLSVersion{TLSVersion1p2}, "  valid_tls_version_min_in: 'TLSv1_2'\n  valid_tls_version_max_in: 'TLSv1_2'", false},
		{"range", []TLSVersion{TLSVersion1p0, TLSVersion1p1, TLSVersion1p2}, "  valid_tls_version_min_in: 'TLSv1'\n  valid_tls_version_max_in: 'TLSv1_2'", false},
		{"none", []TLSVersion{}, "  valid_tls_versions_in: []", false},
		{"gap", []TLSVersion{TLSVersion1p0, TLSVersion1p2}, "  valid_tls_versions_in: ['TLSv1','TLSv1_2']", true},
		{"unknown", []TLSVersion{TLSVersion1p2, TLSVersion("2.0")}, "  valid_tls_versions_in: ['TLSv1_2','']", true},
	}
	for _, test := range tests {
		actual, warning := makeSNIDotYAMLTLSVersionsATS10(test.versions)
		if actual != test.expected {
			t.Errorf("%v: expected %q, actual %q", test.name, test.expected, actual)
		}
		if (warning != "") != test.warn {
			t.Errorf("%v: expected warning %v, actual '%v'", test.name, test.warn, warning)
		}
	}
}
