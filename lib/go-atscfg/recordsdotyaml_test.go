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

// parseRecordsYAML parses the text as YAML, failing the test if it is invalid,
// and returns the root 'records' node.
func parseRecordsYAML(t *testing.T, txt string) map[interface{}]interface{} {
	t.Helper()
	doc := map[string]interface{}{}
	if err := yaml.Unmarshal([]byte(txt), &doc); err != nil {
		t.Fatalf("records.yaml is not valid YAML: %v\n%v", err, txt)
	}
	records, ok := doc["records"]
	if !ok {
		t.Fatalf("expected a 'records' root node, actual: %v", txt)
	}
	if records == nil {
		return map[interface{}]interface{}{}
	}
	rootMap, ok := records.(map[interface{}]interface{})
	if !ok {
		t.Fatalf("expected 'records' to be a map, actual: %T", records)
	}
	return rootMap
}

// recordsYAMLGet returns the value at the dotted path under the records root, and whether it exists.
func recordsYAMLGet(root map[interface{}]interface{}, path string) (interface{}, bool) {
	var node interface{} = root
	for _, part := range strings.Split(path, ".") {
		m, ok := node.(map[interface{}]interface{})
		if !ok {
			return nil, false
		}
		node, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return node, true
}

func makeRecordsYAMLTestServer() *Server {
	server := makeTestRemapServer()
	server.Interfaces = nil
	setIP(server, "192.163.2.99/30")
	setIP6(server, "2001:db8::9/48")
	server.Profile = util.StrPtr("myProfile")
	return server
}

func TestMakeRecordsDotYAML(t *testing.T) {
	hdr := "myHeaderComment"

	paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"CONFIG proxy.config.http.cache.http":                  "INT 1",
		"CONFIG proxy.config.http.insert_response_via_str":     "INT 2",
		"CONFIG proxy.config.proxy_name":                       "STRING __HOSTNAME__",
		"CONFIG proxy.config.net.sock_send_buffer_size_in":     "INT 1M",
		"CONFIG proxy.config.cache.ram_cache.size":             "INT 0x1000",
		"CONFIG proxy.config.http.cache.heuristic_lm_factor":   "FLOAT 0.1",
		"CONFIG proxy.config.http.cache.fuzz.probability":      "FLOAT 1",
		"CONFIG proxy.config.url_remap.remap_required":         "INT 007",
		"CONFIG proxy.config.http.server_ports":                "STRING 80 80:ipv6 443:ssl",
		"CONFIG proxy.config.diags.debug.tags":                 "STRING http|dns",
		"CONFIG proxy.config.product_name":                     "STRING it's 'quoted'",
		"CONFIG proxy.config.http.some_string_that_looks_int":  "STRING 1",
		"CONFIG proxy.config.http.some_string_that_looks_bool": "STRING no",
		"CONFIG proxy.config.http.a_null":                      "STRING NULL",
	})

	server := makeRecordsYAMLTestServer()
	cfg, err := MakeRecordsDotYAML(server, paramData, &RecordsConfigOpts{
		DNSLocalBindServiceAddr: true,
		HdrComment:              hdr,
	})
	if err != nil {
		t.Fatal(err)
	}

	if cfg.ContentType != ContentTypeRecordsDotYAML {
		t.Errorf("expected content type '%v', actual '%v'", ContentTypeRecordsDotYAML, cfg.ContentType)
	}
	if cfg.LineComment != LineCommentRecordsDotYAML {
		t.Errorf("expected line comment '%v', actual '%v'", LineCommentRecordsDotYAML, cfg.LineComment)
	}
	testComment(t, cfg.Text, hdr)
	if strings.Contains(cfg.Text, "records.config") {
		t.Errorf("expected no records.config reference in the output, actual: %v", cfg.Text)
	}

	root := parseRecordsYAML(t, cfg.Text)

	expected := map[string]interface{}{
		"http.cache.http":                  1,
		"http.insert_response_via_str":     2,
		"proxy_name":                       "__FULL_HOSTNAME__", // __HOSTNAME__ replacement, same as records.config
		"net.sock_send_buffer_size_in":     "1M",
		"cache.ram_cache.size":             "0x1000",
		"http.cache.heuristic_lm_factor":   0.1,
		"http.cache.fuzz.probability":      1.0,
		"url_remap.remap_required":         7,
		"http.server_ports":                "80 80:ipv6 443:ssl",
		"diags.debug.tags":                 "http|dns",
		"product_name":                     "it's 'quoted'",
		"http.some_string_that_looks_int":  "1",
		"http.some_string_that_looks_bool": "no",
		"http.a_null":                      nil,
		"outgoing_ip_to_bind":              "192.163.2.99 [2001:db8::9]", // proxy.local.outgoing_ip_to_bind, renamed
		"dns.local_ipv4":                   "192.163.2.99",
		"dns.local_ipv6":                   "[2001:db8::9]",
	}
	for path, exp := range expected {
		act, ok := recordsYAMLGet(root, path)
		if !ok {
			t.Errorf("expected record '%v' in records.yaml, actual: %v", path, cfg.Text)
			continue
		}
		if act != exp {
			t.Errorf("record '%v': expected %#v (%T), actual %#v (%T)", path, exp, exp, act, act)
		}
	}

	// The old local name must be gone: ATS 10 doesn't know it.
	if strings.Contains(cfg.Text, "proxy.local") || strings.Contains(cfg.Text, "local:") {
		t.Errorf("expected proxy.local.outgoing_ip_to_bind to be renamed, actual: %v", cfg.Text)
	}
	// The explicit 'proxy.config.' prefix is implied by the 'records' root.
	if strings.Contains(cfg.Text, "proxy.config") {
		t.Errorf("expected the proxy.config prefix to be dropped, actual: %v", cfg.Text)
	}
}

func TestMakeRecordsDotYAMLDeterministic(t *testing.T) {
	paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"CONFIG proxy.config.a.b": "INT 1",
		"CONFIG proxy.config.a.c": "INT 2",
		"CONFIG proxy.config.b":   "INT 3",
		"CONFIG proxy.config.a.d": "STRING x",
	})
	server := makeRecordsYAMLTestServer()

	first, err := MakeRecordsDotYAML(server, paramData, &RecordsConfigOpts{HdrComment: "h"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		next, err := MakeRecordsDotYAML(server, paramData, &RecordsConfigOpts{HdrComment: "h"})
		if err != nil {
			t.Fatal(err)
		}
		if next.Text != first.Text {
			t.Fatalf("expected deterministic output, got:\n%v\nand:\n%v", first.Text, next.Text)
		}
	}

	expected := `# h
records:
  a:
    b: 1
    c: 2
    d: 'x'
  b: 3
  outgoing_ip_to_bind: '192.163.2.99 [2001:db8::9]'
`
	if first.Text != expected {
		t.Errorf("expected:\n%v\nactual:\n%v", expected, first.Text)
	}
}

func TestMakeRecordsDotYAMLRenamedRecords(t *testing.T) {
	// every record whose name changed in ATS 10: old name -> new name (without proxy.config.)
	expected := map[string]string{
		"proxy.config.output.logfile":                                "output.logfile.name",
		"proxy.config.exec_thread.autoconfig":                        "exec_thread.autoconfig.enabled",
		"proxy.config.hostdb":                                        "hostdb.enabled",
		"proxy.config.tunnel.prewarm":                                "tunnel.prewarm.enabled",
		"proxy.config.ssl.origin_session_cache":                      "ssl.origin_session_cache.enabled",
		"proxy.config.ssl.session_cache":                             "ssl.session_cache.mode",
		"proxy.config.ssl.TLSv1_3":                                   "ssl.TLSv1_3.enabled",
		"proxy.config.ssl.client.TLSv1_3":                            "ssl.client.TLSv1_3.enabled",
		"proxy.local.incoming_ip_to_bind":                            "incoming_ip_to_bind",
		"proxy.local.http.parent_proxy.disable_connect_tunneling":    "http.parent_proxy.disable_connect_tunneling",
		"proxy.config.http.connect_attempts_max_retries_dead_server": "http.connect_attempts_max_retries_down_server",
		"proxy.config.http.connect.dead.policy":                      "http.connect.down.policy",
	}

	for oldName, newPath := range expected {
		category := "CONFIG"
		if strings.HasPrefix(oldName, "proxy.local.") {
			category = "LOCAL"
		}
		paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
			category + " " + oldName: "INT 2",
			// A parent of a renamed record, which is why some of them had to be renamed.
			"CONFIG " + oldName + ".child": "INT 5",
		})
		cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), paramData, &RecordsConfigOpts{NoOutgoingIP: true})
		if err != nil {
			t.Fatalf("%v: %v", oldName, err)
		}
		root := parseRecordsYAML(t, cfg.Text)
		if act, ok := recordsYAMLGet(root, newPath); !ok || act != 2 {
			t.Errorf("expected '%v' to be written as '%v: 2', actual: %v warnings: %v", oldName, newPath, cfg.Text, cfg.Warnings)
		}
	}
}

// TestMakeRecordsDotYAMLHostDBParent tests the example the ATS 10 docs give: a record
// which was both a value and the parent of others cannot be a YAML key, so it was renamed.
func TestMakeRecordsDotYAMLHostDBParent(t *testing.T) {
	paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"CONFIG proxy.config.hostdb":          "INT 1",
		"CONFIG proxy.config.hostdb.size":     "INT 120000",
		"CONFIG proxy.config.hostdb.ttl_mode": "INT 1",
	})
	cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), paramData, &RecordsConfigOpts{NoOutgoingIP: true})
	if err != nil {
		t.Fatal(err)
	}
	root := parseRecordsYAML(t, cfg.Text)
	for path, exp := range map[string]int{"hostdb.enabled": 1, "hostdb.size": 120000, "hostdb.ttl_mode": 1} {
		if act, ok := recordsYAMLGet(root, path); !ok || act != exp {
			t.Errorf("expected '%v: %v', actual: %v", path, exp, cfg.Text)
		}
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("expected no warnings for a clean rename, actual: %v", cfg.Warnings)
	}
}

func TestMakeRecordsDotYAMLRemovedRecords(t *testing.T) {
	removed := map[string]string{ // record => replacement the warning must name, if any
		"proxy.config.http.down_server.abort_threshold":           "",
		"proxy.config.http.parent_proxy.connect_attempts_timeout": "proxy.config.http.connect_attempts_timeout",
		"proxy.config.http.post_connect_attempts_timeout":         "proxy.config.http.connect_attempts_timeout",
		"proxy.config.http.per_server.connection.queue_size":      "",
		"proxy.config.http.per_server.connection.queue_delay":     "",
		"proxy.config.http.keepalive_internal_vc":                 "",
	}
	params := map[string]string{"CONFIG proxy.config.http.keep_alive_enabled_in": "INT 1"}
	for name := range removed {
		params["CONFIG "+name] = "INT 30"
	}

	cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), makeParamsFromMap("myProfile", RecordsFileName, params), &RecordsConfigOpts{NoOutgoingIP: true})
	if err != nil {
		t.Fatal(err)
	}
	root := parseRecordsYAML(t, cfg.Text)

	if act, ok := recordsYAMLGet(root, "http.keep_alive_enabled_in"); !ok || act != 1 {
		t.Errorf("expected the non-removed record to be kept, actual: %v", cfg.Text)
	}
	for name, replacement := range removed {
		short := strings.TrimPrefix(name, "proxy.config.")
		if _, ok := recordsYAMLGet(root, short); ok {
			t.Errorf("expected removed record '%v' to be omitted, actual: %v", name, cfg.Text)
		}
		warned := false
		for _, w := range cfg.Warnings {
			if strings.Contains(w, "'"+name+"'") && strings.Contains(w, "removed in ATS 10") {
				warned = true
				if replacement != "" && !strings.Contains(w, replacement) {
					t.Errorf("expected the warning for '%v' to name replacement '%v', actual: %v", name, replacement, w)
				}
			}
		}
		if !warned {
			t.Errorf("expected a warning for removed record '%v', actual warnings: %v", name, cfg.Warnings)
		}
	}
	// Removed records are never silently remapped to their replacement.
	if _, ok := recordsYAMLGet(root, "http.connect_attempts_timeout"); ok {
		t.Errorf("expected removed records not to be remapped to their replacement, actual: %v", cfg.Text)
	}
}

func TestMakeRecordsDotYAMLNameCollision(t *testing.T) {
	// Both the old and the new name of a renamed record. The one set under the current name wins.
	paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"CONFIG proxy.config.http.connect.dead.policy": "INT 1",
		"CONFIG proxy.config.http.connect.down.policy": "INT 2",
	})
	cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), paramData, &RecordsConfigOpts{NoOutgoingIP: true})
	if err != nil {
		t.Fatal(err)
	}
	root := parseRecordsYAML(t, cfg.Text)
	if act, ok := recordsYAMLGet(root, "http.connect.down.policy"); !ok || act != 2 {
		t.Errorf("expected the record under its current name to win, actual: %v", cfg.Text)
	}
	if len(cfg.Warnings) == 0 {
		t.Errorf("expected a warning about the collision")
	}

	// An explicit outgoing IP Parameter, using the ATS 10 name, wins over the server's address override.
	paramData = makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"CONFIG proxy.config.outgoing_ip_to_bind": "STRING 10.0.0.1",
	})
	cfg, err = MakeRecordsDotYAML(makeRecordsYAMLTestServer(), paramData, &RecordsConfigOpts{})
	if err != nil {
		t.Fatal(err)
	}
	root = parseRecordsYAML(t, cfg.Text)
	if act, ok := recordsYAMLGet(root, "outgoing_ip_to_bind"); !ok || act != "10.0.0.1" {
		t.Errorf("expected the explicit Parameter to win over the server address, actual: %v", cfg.Text)
	}
}

func TestMakeRecordsDotYAMLParentAndValueConflict(t *testing.T) {
	// A record can't have a value and children in YAML. The value is omitted, with a warning, and the children are kept.
	paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"CONFIG proxy.config.foo":     "INT 1",
		"CONFIG proxy.config.foo.bar": "INT 2",
	})
	cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), paramData, &RecordsConfigOpts{NoOutgoingIP: true})
	if err != nil {
		t.Fatal(err)
	}
	root := parseRecordsYAML(t, cfg.Text)
	if act, ok := recordsYAMLGet(root, "foo.bar"); !ok || act != 2 {
		t.Errorf("expected the child record to be kept, actual: %v", cfg.Text)
	}
	warned := false
	for _, w := range cfg.Warnings {
		if strings.Contains(w, "'foo'") && strings.Contains(w, "parent") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("expected a warning about the conflicting parent record, actual: %v", cfg.Warnings)
	}
}

func TestMakeRecordsDotYAMLMalformed(t *testing.T) {
	paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"param0":                          "val0",      // not CONFIG/LOCAL name TYPE value
		"CONFIG proxy.config.a.counter":   "COUNTER 5", // unsupported type
		"CONFIG proxy.config.a.good":      "INT 3",
		"CONFIG proxy.config.a.bad_int":   "INT 12abc",
		"CONFIG proxy.config.a.bad_float": "FLOAT NaN",
		"CONFIG some.other.prefix.thing":  "INT 4",
	})
	cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), paramData, &RecordsConfigOpts{NoOutgoingIP: true})
	if err != nil {
		t.Fatal(err)
	}
	root := parseRecordsYAML(t, cfg.Text) // must still be valid YAML

	if act, ok := recordsYAMLGet(root, "a.good"); !ok || act != 3 {
		t.Errorf("expected the good record to be kept, actual: %v", cfg.Text)
	}
	if _, ok := recordsYAMLGet(root, "a.counter"); ok {
		t.Errorf("expected an unsupported type to be omitted, actual: %v", cfg.Text)
	}
	if act, ok := recordsYAMLGet(root, "a.bad_int"); !ok || act != "12abc" {
		t.Errorf("expected a malformed INT to be written as a string, actual: %v", cfg.Text)
	}
	if act, ok := recordsYAMLGet(root, "a.bad_float"); !ok || act != "NaN" {
		t.Errorf("expected a malformed FLOAT to be written as a string, actual: %v", cfg.Text)
	}
	if act, ok := recordsYAMLGet(root, "some.other.prefix.thing"); !ok || act != 4 {
		t.Errorf("expected a record without the proxy.config prefix to be written under its full name, actual: %v", cfg.Text)
	}
	for _, want := range []string{"param0 val0", "COUNTER", "12abc", "NaN", "some.other.prefix.thing"} {
		found := false
		for _, w := range cfg.Warnings {
			if strings.Contains(w, want) {
				found = true
			}
		}
		if !found {
			t.Errorf("expected a warning mentioning '%v', actual warnings: %v", want, cfg.Warnings)
		}
	}
}

func TestMakeRecordsDotYAMLNoParams(t *testing.T) {
	cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), nil, &RecordsConfigOpts{NoOutgoingIP: true, HdrComment: "hdr"})
	if err != nil {
		t.Fatal(err)
	}
	if expected := "# hdr\nrecords: {}\n"; cfg.Text != expected {
		t.Errorf("expected '%v', actual '%v'", expected, cfg.Text)
	}
	parseRecordsYAML(t, cfg.Text)
}

func TestMakeRecordsDotYAMLNilOpts(t *testing.T) {
	if _, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestMakeRecordsDotYAMLMissingProfile(t *testing.T) {
	server := makeRecordsYAMLTestServer()
	server.Profile = nil
	if _, err := MakeRecordsDotYAML(server, nil, nil); err == nil {
		t.Errorf("expected an error for a server with no profile")
	}
}

// TestMakeRecordsDotYAMLOnlyUsesRecordsConfigParams tests records.yaml is made from the
// same Parameters as records.config: the ones with the config file 'records.config'.
func TestMakeRecordsDotYAMLOnlyUsesRecordsConfigParams(t *testing.T) {
	params := append(
		makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
			"CONFIG proxy.config.a": "INT 1",
		}),
		tc.Parameter{Name: "location", ConfigFile: RecordsFileName, Value: "/opt/trafficserver/etc/trafficserver", Profiles: []byte(`["myProfile"]`)},
		tc.Parameter{Name: "CONFIG proxy.config.other", ConfigFile: "plugin.config", Value: "INT 9", Profiles: []byte(`["myProfile"]`)},
	)
	cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), params, &RecordsConfigOpts{NoOutgoingIP: true})
	if err != nil {
		t.Fatal(err)
	}
	root := parseRecordsYAML(t, cfg.Text)
	if len(root) != 1 {
		t.Errorf("expected only the records.config Parameter record (and not 'location' or other files' Parameters), actual: %v", cfg.Text)
	}
}

// TestMakeRecordsDotConfigUnchanged guards that records.config generation does not know about the
// records.yaml name mapping, which must stay in recordsdotyaml.go.
func TestMakeRecordsDotConfigUnchanged(t *testing.T) {
	paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"CONFIG proxy.config.hostdb":                     "INT 1",
		"CONFIG proxy.config.http.connect.dead.policy":   "INT 1",
		"CONFIG proxy.config.http.keepalive_internal_vc": "INT 1",
	})
	cfg, err := MakeRecordsDotConfig(makeRecordsYAMLTestServer(), paramData, &RecordsConfigOpts{HdrComment: "hdr"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"CONFIG proxy.config.hostdb INT 1\n",
		"CONFIG proxy.config.http.connect.dead.policy INT 1\n",
		"CONFIG proxy.config.http.keepalive_internal_vc INT 1\n",
		"LOCAL proxy.local.outgoing_ip_to_bind STRING 192.163.2.99 [2001:db8::9]\n",
	} {
		if !strings.Contains(cfg.Text, want) {
			t.Errorf("expected records.config to contain '%v', actual: %v", want, cfg.Text)
		}
	}
}

func TestATSUsesRecordsDotYAML(t *testing.T) {
	makeParams := func(version string) []tc.Parameter {
		if version == "" {
			return nil
		}
		return []tc.Parameter{{Name: "trafficserver", ConfigFile: "package", Value: version}}
	}
	tests := map[string]bool{
		"":                  false, // no Parameter: default version, records.config
		"5":                 false,
		"7.1.2-1.el7":       false,
		"9.1.4-0.el8":       false,
		"9.2.5":             false,
		"10":                true,
		"10.0.0-1.el9":      true,
		"10.2.1-0.ed439a00": true,
		"11.0.0":            true,
		"not-a-version":     false, // malformed: default version
	}
	for version, expected := range tests {
		actual, _ := ATSUsesRecordsDotYAML(makeParams(version))
		if actual != expected {
			t.Errorf("version '%v': expected %v, actual %v", version, expected, actual)
		}
	}
}

func TestRecordsYAMLScalar(t *testing.T) {
	tests := []struct {
		typ      string
		val      string
		expected string
		warn     bool
	}{
		{"INT", "0", "0", false},
		{"INT", "-5", "-5", false},
		{"INT", "+5", "5", false},
		{"INT", "007", "7", false},
		{"INT", "18446744073709551615", "18446744073709551615", false}, // max uint64
		{"INT", "0x1F", `'0x1F'`, false},
		{"INT", "64G", `'64G'`, false},
		{"INT", "1K", `'1K'`, false},
		{"INT", "5s", `'5s'`, true},
		{"INT", "99999999999999999999999", `'99999999999999999999999'`, true},
		{"FLOAT", "0.5", "0.5", false},
		{"FLOAT", "1", "1.0", false},
		{"FLOAT", "1e3", "1000.0", false},
		{"FLOAT", "abc", `'abc'`, true},
		{"FLOAT", "Inf", `'Inf'`, true},
		{"STRING", "abc", `'abc'`, false},
		{"STRING", "", `''`, false},
		{"STRING", "a: b # c", `'a: b # c'`, false},
		{"STRING", "it's", `'it''s'`, false},
		{"STRING", "tab\there", "'tab\there'", false},
		{"STRING", "bell\x07", `"bell\a"`, false},
		{"STRING", "NULL", "null", false},
		{"STRING", "nullptr", "null", false},
		{"INT", "NULL", "null", false},
	}
	for _, test := range tests {
		actual, warn := recordsYAMLScalar(test.typ, test.val)
		if actual != test.expected {
			t.Errorf("%v %q: expected %q, actual %q", test.typ, test.val, test.expected, actual)
		}
		if (warn != "") != test.warn {
			t.Errorf("%v %q: expected warning %v, actual '%v'", test.typ, test.val, test.warn, warn)
		}
	}
}

func TestRecordsYAMLKey(t *testing.T) {
	tests := map[string]string{
		"http":      "http",
		"TLSv1_3":   "TLSv1_3",
		"a-b":       "a-b",
		"_x":        "_x",
		"yes":       "'yes'",
		"No":        "'No'",
		"null":      "'null'",
		"123":       "'123'",
		"a b":       "'a b'",
		"":          "''",
		"has:colon": "'has:colon'",
	}
	for key, expected := range tests {
		if actual := recordsYAMLKey(key); actual != expected {
			t.Errorf("key %q: expected %q, actual %q", key, expected, actual)
		}
	}
}

func TestMakeConfigFilesListRecordsYAML(t *testing.T) {
	makeServer := func() *Server {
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
		return server
	}
	param := func(configFile string, name string, value string) tc.Parameter {
		return tc.Parameter{Name: name, ConfigFile: configFile, Value: value, Profiles: []byte(`["myserverprofile"]`)}
	}
	cfgDir := "/etc/foo/trafficserver"

	makeList := func(atsVersion string, extra ...tc.Parameter) map[string]string {
		t.Helper()
		serverParams := append([]tc.Parameter{}, extra...)
		if atsVersion != "" {
			serverParams = append(serverParams, param("package", "trafficserver", atsVersion))
		}
		files, _, err := MakeConfigFilesList(cfgDir, makeServer(), serverParams, nil, nil, nil, nil, nil, &ConfigFilesListOpts{})
		if err != nil {
			t.Fatalf("MakeConfigFilesList: %v", err)
		}
		byName := map[string]string{}
		for _, f := range files {
			byName[f.Name] = f.Path
		}
		return byName
	}

	// ATS 10, no location Parameter: the required file is records.yaml, and never records.config.
	files := makeList("10.2.1-1.el9")
	if path, ok := files["records.yaml"]; !ok || path != cfgDir {
		t.Errorf("ATS 10: expected records.yaml at '%v', actual: %v", cfgDir, files)
	}
	if _, ok := files["records.config"]; ok {
		t.Errorf("ATS 10: expected no records.config, because ATS 10 will not start with it, actual: %v", files)
	}

	// ATS 10, with the usual records.config location Parameter: same location, new name.
	files = makeList("10.2.1-1.el9", param("records.config", "location", "/my/location/"))
	if path, ok := files["records.yaml"]; !ok || path != "/my/location/" {
		t.Errorf("ATS 10: expected the records.config location to be used for records.yaml, actual: %v", files)
	}
	if _, ok := files["records.config"]; ok {
		t.Errorf("ATS 10: expected no records.config, actual: %v", files)
	}

	// ATS 10, with a records.yaml location Parameter as well as records.config: records.yaml's wins.
	files = makeList("10.2.1-1.el9", param("records.config", "location", "/old/"), param("records.yaml", "location", "/new/"))
	if path, ok := files["records.yaml"]; !ok || path != "/new/" {
		t.Errorf("ATS 10: expected the records.yaml location Parameter to win, actual: %v", files)
	}
	if _, ok := files["records.config"]; ok {
		t.Errorf("ATS 10: expected no records.config, actual: %v", files)
	}

	// Other required files are unchanged for ATS 10.
	for _, name := range []string{"sni.yaml", "ip_allow.yaml", "remap.config", "plugin.config"} {
		if _, ok := files[name]; !ok {
			t.Errorf("ATS 10: expected required file '%v', actual: %v", name, files)
		}
	}

	// ATS 9, and no version at all: unchanged, records.config.
	for _, version := range []string{"9.1.4-0.el8", "9.2.5", ""} {
		files = makeList(version, param("records.config", "location", "/my/location/"))
		if path, ok := files["records.config"]; !ok || path != "/my/location/" {
			t.Errorf("ATS '%v': expected records.config at '/my/location/', actual: %v", version, files)
		}
		if _, ok := files["records.yaml"]; ok {
			t.Errorf("ATS '%v': expected no records.yaml, actual: %v", version, files)
		}
		files = makeList(version)
		if path, ok := files["records.config"]; !ok || path != cfgDir {
			t.Errorf("ATS '%v': expected the required records.config at '%v', actual: %v", version, cfgDir, files)
		}
	}
}

func TestRequiredFiles10(t *testing.T) {
	nine := requiredFiles(9)
	ten := requiredFiles(10)
	if len(nine) != len(ten) {
		t.Fatalf("expected the same number of required files, ATS 9: %v ATS 10: %v", nine, ten)
	}
	for i := range nine {
		expected := nine[i]
		if expected == "records.config" {
			expected = "records.yaml"
		}
		if ten[i] != expected {
			t.Errorf("expected required file %v '%v', actual '%v'", i, expected, ten[i])
		}
	}
}

func TestATSUsesRecordsDotYAMLInstalled(t *testing.T) {
	makeParams := func(version string) []tc.Parameter {
		if version == "" {
			return nil
		}
		return []tc.Parameter{{Name: "trafficserver", ConfigFile: "package", Value: version}}
	}

	tests := []struct {
		name         string
		paramVersion string // the Profile Parameter; empty for none
		installed    int    // the installed ATS major version; 0 for unknown
		expectedYAML bool
		expectedWarn bool // whether the installed ATS is expected to override the Parameter, with a warning
	}{
		// installed ATS unknown: the Parameter decides, as before
		{"unknown installed, Parameter 10", "10.2.1", 0, true, false},
		{"unknown installed, Parameter 9", "9.1.4", 0, false, false},
		{"unknown installed, no Parameter", "", 0, false, false},

		// installed ATS 10: always records.yaml
		{"installed 10, Parameter 10", "10.2.1", 10, true, false},
		{"installed 10, Parameter 9", "9.1.4", 10, true, true},
		{"installed 10, no Parameter", "", 10, true, true},
		{"installed 11, Parameter 10", "10.0.0", 11, true, false},

		// installed ATS 9: always records.config
		{"installed 9, Parameter 9", "9.1.4", 9, false, false},
		{"installed 9, Parameter 10", "10.2.1", 9, false, true},
		{"installed 9, no Parameter", "", 9, false, false},
		{"installed 8, Parameter 9", "9.1.4", 8, false, false},
		{"installed 7, Parameter 10", "10.2.1", 7, false, true},
	}
	for _, test := range tests {
		actual, warnings := ATSUsesRecordsDotYAMLInstalled(makeParams(test.paramVersion), test.installed)
		if actual != test.expectedYAML {
			t.Errorf("%v: expected records.yaml %v, actual %v", test.name, test.expectedYAML, actual)
		}
		warned := false
		for _, warning := range warnings {
			if strings.Contains(warning, "the installed ATS is version") {
				warned = true
			}
		}
		if warned != test.expectedWarn {
			t.Errorf("%v: expected an installed-version override warning %v, actual %v, warnings: %v", test.name, test.expectedWarn, warned, warnings)
		}
	}

	// ATSUsesRecordsDotYAML only considers the Parameter.
	if actual, _ := ATSUsesRecordsDotYAML(makeParams("10.2.1")); !actual {
		t.Errorf("expected ATSUsesRecordsDotYAML to use the Parameter, for ATS 10")
	}
	if actual, _ := ATSUsesRecordsDotYAML(makeParams("9.1.4")); actual {
		t.Errorf("expected ATSUsesRecordsDotYAML to use the Parameter, for ATS 9")
	}
}

func TestMakeConfigFilesListRecordsInstalledATS(t *testing.T) {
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

	cfgDir := "/etc/foo/trafficserver"
	recordsLocation := tc.Parameter{Name: "location", ConfigFile: "records.config", Value: "/my/location/", Profiles: []byte(`["myserverprofile"]`)}

	makeList := func(paramVersion string, installed int, withLocation bool) (map[string]string, []string) {
		t.Helper()
		serverParams := []tc.Parameter{}
		if paramVersion != "" {
			serverParams = append(serverParams, tc.Parameter{Name: "trafficserver", ConfigFile: "package", Value: paramVersion, Profiles: []byte(`["myserverprofile"]`)})
		}
		if withLocation {
			serverParams = append(serverParams, recordsLocation)
		}
		files, warnings, err := MakeConfigFilesList(cfgDir, server, serverParams, nil, nil, nil, nil, nil, &ConfigFilesListOpts{InstalledATSMajorVersion: installed})
		if err != nil {
			t.Fatalf("MakeConfigFilesList: %v", err)
		}
		byName := map[string]string{}
		for _, f := range files {
			byName[f.Name] = f.Path
		}
		return byName, warnings
	}

	tests := []struct {
		name         string
		paramVersion string
		installed    int
		withLocation bool
		expectedFile string // the records file expected, and the other must not be there
		expectedPath string
		expectedWarn bool // whether the installed ATS is expected to override the Parameter, with a warning
	}{
		{"installed 10, no Parameter, no location", "", 10, false, "records.yaml", cfgDir, true},
		{"installed 10, no Parameter, location", "", 10, true, "records.yaml", "/my/location/", true},
		{"installed 10, Parameter 9, location", "9.1.4", 10, true, "records.yaml", "/my/location/", true},
		{"installed 10, Parameter 10, no location", "10.2.1", 10, false, "records.yaml", cfgDir, false},
		{"installed 9, Parameter 10, no location", "10.2.1", 9, false, "records.config", cfgDir, true},
		{"installed 9, Parameter 10, location", "10.2.1", 9, true, "records.config", "/my/location/", true},
		{"installed 9, no Parameter, location", "", 9, true, "records.config", "/my/location/", false},
		{"installed 9, Parameter 9, no location", "9.1.4", 9, false, "records.config", cfgDir, false},
		{"unknown installed, Parameter 10, location", "10.2.1", 0, true, "records.yaml", "/my/location/", false},
		{"unknown installed, Parameter 9, location", "9.1.4", 0, true, "records.config", "/my/location/", false},
		{"unknown installed, no Parameter, no location", "", 0, false, "records.config", cfgDir, false},
	}
	for _, test := range tests {
		files, warnings := makeList(test.paramVersion, test.installed, test.withLocation)

		if path, ok := files[test.expectedFile]; !ok || path != test.expectedPath {
			t.Errorf("%v: expected %v at '%v', actual files: %v", test.name, test.expectedFile, test.expectedPath, files)
		}
		other := "records.yaml"
		if test.expectedFile == "records.yaml" {
			other = "records.config"
		}
		if _, ok := files[other]; ok {
			t.Errorf("%v: expected no %v, because it isn't what this server's ATS reads, actual files: %v", test.name, other, files)
		}

		// the mismatch between the Parameter and the installed ATS is logged
		warned := false
		for _, warning := range warnings {
			if strings.Contains(warning, "the installed ATS is version") {
				warned = true
			}
		}
		if warned != test.expectedWarn {
			t.Errorf("%v: expected an installed-version override warning %v, actual %v, warnings: %v", test.name, test.expectedWarn, warned, warnings)
		}
	}
}

func TestRequiredFilesWithRecords(t *testing.T) {
	for _, atsMajorVer := range []int{5, 8, 9, 10, 11} {
		for _, recordsYAML := range []bool{false, true} {
			expectedRecords := "records.config"
			if recordsYAML {
				expectedRecords = "records.yaml"
			}
			base := requiredFiles(atsMajorVer)
			actual := requiredFilesWithRecords(atsMajorVer, recordsYAML)
			if len(actual) != len(base) {
				t.Fatalf("ATS %v recordsYAML %v: expected %v files, actual %v", atsMajorVer, recordsYAML, base, actual)
			}
			for i := range base {
				expected := base[i]
				if expected == "records.config" || expected == "records.yaml" {
					expected = expectedRecords
				}
				if actual[i] != expected {
					t.Errorf("ATS %v recordsYAML %v: expected file %v '%v', actual '%v'", atsMajorVer, recordsYAML, i, expected, actual[i])
				}
			}
		}
	}
}

func TestSplitRecordsConfigLine(t *testing.T) {
	tests := []struct {
		line     string
		category string
		name     string
		typ      string
		val      string
		ok       bool
	}{
		{"CONFIG proxy.config.a INT 1", "CONFIG", "proxy.config.a", "INT", "1", true},
		{"LOCAL proxy.local.b STRING a b  c", "LOCAL", "proxy.local.b", "STRING", "a b  c", true},
		// a name with a trailing space
		{"CONFIG proxy.config.a  STRING x", "CONFIG", "proxy.config.a", "STRING", "x", true},
		{"CONFIG  proxy.config.a STRING x", "CONFIG", "proxy.config.a", "STRING", "x", true},
		{"CONFIG\tproxy.config.a\tINT\t5", "CONFIG", "proxy.config.a", "INT", "5", true},
		// an empty value
		{"CONFIG proxy.config.a STRING ", "CONFIG", "proxy.config.a", "STRING", "", true},
		// no value
		{"CONFIG proxy.config.a STRING", "", "", "", "", false},
		{"CONFIG proxy.config.a", "", "", "", "", false},
		{"param0 val0", "", "", "", "", false},
		{"", "", "", "", "", false},
	}
	for _, test := range tests {
		category, name, typ, val, ok := splitRecordsConfigLine(test.line)
		if category != test.category || name != test.name || typ != test.typ || val != test.val || ok != test.ok {
			t.Errorf("splitRecordsConfigLine(%q): expected (%q, %q, %q, %q, %v), actual (%q, %q, %q, %q, %v)",
				test.line, test.category, test.name, test.typ, test.val, test.ok, category, name, typ, val, ok)
		}
	}
}

// TestMakeRecordsDotYAMLStraySpaces tests Parameters with a stray space in their name, which exist in real
// Profiles, are written, and not dropped: records.config has them with two spaces, which ATS accepts.
func TestMakeRecordsDotYAMLStraySpaces(t *testing.T) {
	paramData := makeParamsFromMap("myProfile", RecordsFileName, map[string]string{
		"CONFIG proxy.config.cluster.cluster_configuration ": "STRING cluster.config",
		"CONFIG proxy.config.a.spaces":                       "STRING two  spaces",
	})
	cfg, err := MakeRecordsDotYAML(makeRecordsYAMLTestServer(), paramData, &RecordsConfigOpts{NoOutgoingIP: true})
	if err != nil {
		t.Fatal(err)
	}
	root := parseRecordsYAML(t, cfg.Text)
	for path, expected := range map[string]string{
		"cluster.cluster_configuration": "cluster.config",
		"a.spaces":                      "two  spaces",
	} {
		if actual, ok := recordsYAMLGet(root, path); !ok || actual != expected {
			t.Errorf("expected '%v: %v', actual: %v warnings: %v", path, expected, cfg.Text, cfg.Warnings)
		}
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("expected no warnings, actual: %v", cfg.Warnings)
	}
}
