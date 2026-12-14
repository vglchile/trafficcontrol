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
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/apache/trafficcontrol/lib/go-tc"
)

// RecordsYAMLFileName is the name of the ATS 10+ records file.
//
// Note the Parameters which generate it are still the ones with the config
// file name RecordsFileName ("records.config"), so existing Profiles do not
// need to change when moving to ATS 10. See MakeRecordsDotYAML.
const RecordsYAMLFileName = "records.yaml"
const ContentTypeRecordsDotYAML = ContentTypeYAML
const LineCommentRecordsDotYAML = LineCommentHash

// RecordsDotYAMLMinATSMajorVersion is the first ATS major version which reads
// records.yaml instead of records.config.
//
// From ATS 10, traffic_server refuses to start if a readable records.config
// exists in its config directory, so for those versions records.config must
// not be generated at all.
const RecordsDotYAMLMinATSMajorVersion = 10

// ATSUsesRecordsDotYAML returns whether the ATS version configured on the
// Server's Profile (the 'package' 'trafficserver' Parameter) uses records.yaml
// instead of records.config, and any warnings getting the version.
//
// If the version cannot be determined, the default version is used, which
// results in false (records.config).
//
// This only considers the Profile Parameter. To also consider the ATS version
// installed on the host, see ATSUsesRecordsDotYAMLInstalled.
func ATSUsesRecordsDotYAML(serverParams []tc.Parameter) (bool, []string) {
	return ATSUsesRecordsDotYAMLInstalled(serverParams, 0)
}

// ATSUsesRecordsDotYAMLInstalled returns whether the records file is
// records.yaml (ATS 10 and later) instead of records.config (ATS 9 and
// earlier), and any warnings.
//
// installedATSMajorVersion is the major version of the ATS installed on the
// host, or 0 if it isn't known. If it is known, it decides, in both directions:
// ATS 10 gets records.yaml and ATS 9 gets records.config, even if the Profile's
// 'package' 'trafficserver' Parameter is missing or says otherwise, because
// only the files the installed ATS actually reads are of any use. ATS 10 refuses
// to start if a records.config exists.
//
// If it isn't known, the Profile Parameter decides.
func ATSUsesRecordsDotYAMLInstalled(serverParams []tc.Parameter, installedATSMajorVersion int) (bool, []string) {
	atsMajorVer, warnings := getATSMajorVersion(serverParams)
	usesYAML, mismatchWarning := recordsDotYAMLDecision(atsMajorVer, installedATSMajorVersion)
	if mismatchWarning != "" {
		warnings = append(warnings, mismatchWarning)
	}
	return usesYAML, warnings
}

// recordsDotYAMLDecision returns whether the records file is records.yaml, given
// the major version from the Profile Parameter and the major version of the
// installed ATS, which is 0 if unknown. See ATSUsesRecordsDotYAMLInstalled.
//
// If the installed version is known and disagrees with the Profile Parameter about
// the records file, returns a warning saying which one was followed.
func recordsDotYAMLDecision(paramATSMajorVersion int, installedATSMajorVersion int) (bool, string) {
	paramUsesYAML := paramATSMajorVersion >= RecordsDotYAMLMinATSMajorVersion
	if installedATSMajorVersion <= 0 {
		return paramUsesYAML, ""
	}

	installedUsesYAML := installedATSMajorVersion >= RecordsDotYAMLMinATSMajorVersion
	if installedUsesYAML == paramUsesYAML {
		return installedUsesYAML, ""
	}

	recordsFile := RecordsFileName
	if installedUsesYAML {
		recordsFile = RecordsYAMLFileName
	}
	return installedUsesYAML, "the Profile 'package' 'trafficserver' Parameter is for ATS " + strconv.Itoa(paramATSMajorVersion) + " (or is missing), but the installed ATS is version " + strconv.Itoa(installedATSMajorVersion) + ", generating " + recordsFile + " for the installed ATS"
}

// recordsYAMLRenamedRecords maps records.config record names, which changed
// in ATS 10, to their new names. This is the ONLY place record names are
// mapped for records.yaml; records.config generation never uses it.
//
// Names are the full record names, as written in records.config.
//
// Sources:
//   - The ATS 10 converter, tools/records/convert2yaml.py (Renamed_Records).
//     A record cannot be both a value and the parent of other records in YAML,
//     so records which were a value and also a parent were given a leaf name,
//     e.g. "enabled" or "mode". The proxy.local.* IP bind records are now
//     proxy.config.*.
//   - The ATS 10 upgrade notes (doc/release-notes/upgrading.en.rst), v10.0
//     records.yaml changes, for the renames the converter does not do.
var recordsYAMLRenamedRecords = map[string]string{
	// convert2yaml.py
	"proxy.config.output.logfile":                             "proxy.config.output.logfile.name",
	"proxy.config.exec_thread.autoconfig":                     "proxy.config.exec_thread.autoconfig.enabled",
	"proxy.config.hostdb":                                     "proxy.config.hostdb.enabled",
	"proxy.config.tunnel.prewarm":                             "proxy.config.tunnel.prewarm.enabled",
	"proxy.config.ssl.origin_session_cache":                   "proxy.config.ssl.origin_session_cache.enabled",
	"proxy.config.ssl.session_cache":                          "proxy.config.ssl.session_cache.mode",
	"proxy.config.ssl.TLSv1_3":                                "proxy.config.ssl.TLSv1_3.enabled",
	"proxy.config.ssl.client.TLSv1_3":                         "proxy.config.ssl.client.TLSv1_3.enabled",
	"proxy.local.incoming_ip_to_bind":                         "proxy.config.incoming_ip_to_bind",
	"proxy.local.outgoing_ip_to_bind":                         "proxy.config.outgoing_ip_to_bind",
	"proxy.local.http.parent_proxy.disable_connect_tunneling": "proxy.config.http.parent_proxy.disable_connect_tunneling",
	// ATS 10 upgrade notes
	"proxy.config.http.connect_attempts_max_retries_dead_server": "proxy.config.http.connect_attempts_max_retries_down_server",
	"proxy.config.http.connect.dead.policy":                      "proxy.config.http.connect.down.policy",
}

// recordsYAMLRemovedRecords is the records which no longer exist in ATS 10
// (ATS 10 upgrade notes), mapped to the record to use instead, or the empty
// string if there is none.
//
// Removed records are omitted from records.yaml, with a warning. They are
// deliberately not remapped to their replacement: the replacement may also be
// set explicitly, and may not have the same semantics.
var recordsYAMLRemovedRecords = map[string]string{
	"proxy.config.http.down_server.abort_threshold":           "",
	"proxy.config.http.parent_proxy.connect_attempts_timeout": "proxy.config.http.connect_attempts_timeout",
	"proxy.config.http.post_connect_attempts_timeout":         "proxy.config.http.connect_attempts_timeout",
	"proxy.config.http.per_server.connection.queue_size":      "",
	"proxy.config.http.per_server.connection.queue_delay":     "",
	"proxy.config.http.keepalive_internal_vc":                 "",
}

// recordsYAMLNamePrefixes are the record name prefixes which are implied by the
// records.yaml 'records' root node, and so are dropped from the name.
var recordsYAMLNamePrefixes = []string{"proxy.config.", "local.config."}

var recordsYAMLSafeKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
var recordsYAMLDecimalIntRe = regexp.MustCompile(`^[+-]?[0-9]+$`)

// recordsYAMLReservedKeys are YAML words which must be quoted to be keys.
var recordsYAMLReservedKeys = map[string]struct{}{
	"y": {}, "n": {}, "yes": {}, "no": {}, "true": {}, "false": {}, "on": {}, "off": {}, "null": {},
}

// MakeRecordsDotYAML generates the ATS 10+ records.yaml.
//
// It is generated from exactly the same Parameters and options as
// MakeRecordsDotConfig: the Parameters with the config file name
// 'records.config', plus the same server-derived overrides (outgoing IP, via
// strings, DNS local bind). In fact, it calls MakeRecordsDotConfig, and then
// converts the result to YAML, so both always agree on which records are set.
//
// The conversion follows the official ATS tool, tools/records/convert2yaml.py,
// and the ATS 10 upgrade notes: see recordsYAMLRenamedRecords and
// recordsYAMLRemovedRecords for the record names which changed.
func MakeRecordsDotYAML(
	server *Server,
	serverParams []tc.Parameter,
	opt *RecordsConfigOpts,
) (Cfg, error) {
	if opt == nil {
		opt = &RecordsConfigOpts{}
	}

	// We write our own header comment, so don't have the legacy generator add one.
	legacyOpt := *opt
	legacyOpt.HdrComment = ""
	legacy, err := MakeRecordsDotConfig(server, serverParams, &legacyOpt)
	if err != nil {
		return Cfg{}, err
	}
	warnings := legacy.Warnings

	records, convWarns := recordsConfigTextToYAMLRecords(legacy.Text)
	warnings = append(warnings, convWarns...)

	txt := makeHdrComment(opt.HdrComment) + renderRecordsYAML(records)

	return Cfg{
		Text:        txt,
		ContentType: ContentTypeRecordsDotYAML,
		LineComment: LineCommentRecordsDotYAML,
		Warnings:    warnings,
	}, nil
}

// recordsYAMLRecord is a single records.config line, after record name mapping.
type recordsYAMLRecord struct {
	name    string // the records.yaml dotted name, without the implied 'records' root and 'proxy.config.' prefix.
	typ     string // INT, FLOAT, or STRING
	val     string
	renamed bool // whether the name was changed by recordsYAMLRenamedRecords
}

// recordsConfigTextToYAMLRecords parses records.config text (as generated by
// MakeRecordsDotConfig) into records for records.yaml, mapping and dropping
// records which changed in ATS 10.
//
// Lines must be in the form "CONFIG|LOCAL <name> INT|FLOAT|STRING <value>".
// Anything else is dropped, with a warning.
func recordsConfigTextToYAMLRecords(txt string) ([]recordsYAMLRecord, []string) {
	warnings := []string{}
	byName := map[string]recordsYAMLRecord{}

	for _, line := range strings.Split(txt, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		_, origName, typ, val, ok := splitRecordsConfigLine(line)
		if !ok {
			warnings = append(warnings, "records.yaml: records.config line '"+line+"' is not in the form 'CONFIG|LOCAL name TYPE value', omitting")
			continue
		}

		if typ != "INT" && typ != "FLOAT" && typ != "STRING" {
			warnings = append(warnings, "records.yaml: record '"+origName+"' has unsupported type '"+typ+"' (expected INT, FLOAT, or STRING), omitting")
			continue
		}

		if replacement, removed := recordsYAMLRemovedRecords[origName]; removed {
			msg := "records.yaml: record '" + origName + "' was removed in ATS 10, omitting"
			if replacement != "" {
				msg += "; use '" + replacement + "' instead"
			}
			warnings = append(warnings, msg)
			continue
		}

		name := origName
		renamed := false
		if newName, ok := recordsYAMLRenamedRecords[origName]; ok {
			name = newName
			renamed = true
		}

		hadPrefix := false
		for _, prefix := range recordsYAMLNamePrefixes {
			if strings.HasPrefix(name, prefix) {
				name = strings.TrimPrefix(name, prefix)
				hadPrefix = true
				break
			}
		}
		if !hadPrefix {
			warnings = append(warnings, "records.yaml: record '"+origName+"' does not start with 'proxy.config.', writing it under its full name")
		}

		rec := recordsYAMLRecord{name: name, typ: typ, val: val, renamed: renamed}
		if existing, ok := byName[name]; ok {
			// Two records became the same YAML key, e.g. both the old name and the
			// new name of a renamed record are set. The one set under its current
			// name wins.
			keep, drop := existing, rec
			if existing.renamed && !rec.renamed {
				keep, drop = rec, existing
			}
			warnings = append(warnings, "records.yaml: multiple records map to '"+name+"', using the value '"+keep.val+"' and omitting '"+drop.val+"'")
			byName[name] = keep
			continue
		}
		byName[name] = rec
	}

	// A YAML key can hold a value or child records, not both. A record which is
	// also the parent of other records cannot be written, unless renamed above.
	parents := map[string]string{} // parent name => name of one of its children
	for name := range byName {
		for i := 0; i < len(name); i++ {
			if name[i] != '.' {
				continue
			}
			parents[name[:i]] = name
		}
	}

	records := make([]recordsYAMLRecord, 0, len(byName))
	for name, rec := range byName {
		if child, ok := parents[name]; ok {
			warnings = append(warnings, "records.yaml: record '"+name+"' has a value, but is also the parent of record '"+child+"', which cannot be written in YAML, omitting '"+name+"'")
			continue
		}
		records = append(records, rec)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].name < records[j].name })

	scalarWarnings := []string{}
	for i := range records {
		var w string
		records[i].val, w = recordsYAMLScalar(records[i].typ, records[i].val)
		if w != "" {
			scalarWarnings = append(scalarWarnings, "records.yaml: record '"+records[i].name+"' "+w)
		}
	}
	warnings = append(warnings, scalarWarnings...)

	return records, warnings
}

// splitRecordsConfigLine splits a records.config line into its category (CONFIG or LOCAL), record
// name, type, and value, and returns whether the line had all four.
//
// Any whitespace may separate them, as ATS allows. This matters because Parameters in real
// Profiles have names or values with a stray space, such as 'CONFIG proxy.config.x ', which
// make the generated line have two spaces. The value is the rest of the line, and may contain spaces.
func splitRecordsConfigLine(line string) (string, string, string, string, bool) {
	const whitespace = " \t"
	fields := [3]string{}
	rest := line
	for i := range fields {
		rest = strings.TrimLeft(rest, whitespace)
		end := strings.IndexAny(rest, whitespace)
		if end < 0 {
			return "", "", "", "", false
		}
		fields[i] = rest[:end]
		rest = rest[end:]
	}
	return fields[0], fields[1], fields[2], strings.TrimLeft(rest, whitespace), true
}

// recordsYAMLScalar returns the YAML text of the records.config value of the
// given type, and a warning if the value was malformed for its type.
//
// Strings, and the numbers with a unit or in hex (which are strings in YAML,
// as ATS parses them itself), are always single quoted, so YAML can never
// misinterpret them, e.g. a string of '1' or 'no'.
func recordsYAMLScalar(typ string, val string) (string, string) {
	if val == "nullptr" || val == "NULL" {
		return "null", ""
	}
	switch typ {
	case "INT":
		v := strings.TrimSpace(val)
		if strings.HasPrefix(v, "0x") || strings.HasPrefix(v, "0X") || strings.HasSuffix(v, "K") || strings.HasSuffix(v, "M") || strings.HasSuffix(v, "G") || strings.HasSuffix(v, "T") {
			return recordsYAMLQuote(v), ""
		}
		if recordsYAMLDecimalIntRe.MatchString(v) {
			if i, err := strconv.ParseInt(v, 10, 64); err == nil {
				return strconv.FormatInt(i, 10), ""
			}
			if u, err := strconv.ParseUint(v, 10, 64); err == nil {
				return strconv.FormatUint(u, 10), ""
			}
		}
		return recordsYAMLQuote(val), "has a malformed INT value '" + val + "', writing it as a string"
	case "FLOAT":
		v := strings.TrimSpace(val)
		if f, err := strconv.ParseFloat(v, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			s := strconv.FormatFloat(f, 'f', -1, 64)
			if !strings.Contains(s, ".") {
				s += ".0"
			}
			return s, ""
		}
		return recordsYAMLQuote(val), "has a malformed FLOAT value '" + val + "', writing it as a string"
	}
	return recordsYAMLQuote(val), ""
}

// recordsYAMLQuote returns s as a YAML quoted scalar.
func recordsYAMLQuote(s string) string {
	for _, r := range s {
		if (r < 0x20 && r != '\t') || r == 0x7f {
			// Control characters can't be in single quotes. This is a valid YAML
			// double-quoted string, which has the same escapes as Go.
			return strconv.Quote(s)
		}
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func recordsYAMLKey(key string) string {
	if _, reserved := recordsYAMLReservedKeys[strings.ToLower(key)]; !reserved && recordsYAMLSafeKeyRe.MatchString(key) {
		return key
	}
	return recordsYAMLQuote(key)
}

// recordsYAMLNode is a node in the tree of records.yaml keys.
type recordsYAMLNode struct {
	children map[string]*recordsYAMLNode
	val      string // the YAML text of the value; only for leaves
}

// renderRecordsYAML returns the records.yaml text, with the 'records' root
// node, 2 space indents, and keys sorted so the output is deterministic.
func renderRecordsYAML(records []recordsYAMLRecord) string {
	if len(records) == 0 {
		return "records: {}\n"
	}

	root := &recordsYAMLNode{children: map[string]*recordsYAMLNode{}}
	for _, rec := range records {
		node := root
		for _, part := range strings.Split(rec.name, ".") {
			child, ok := node.children[part]
			if !ok {
				child = &recordsYAMLNode{children: map[string]*recordsYAMLNode{}}
				node.children[part] = child
			}
			node = child
		}
		node.val = rec.val
	}

	sb := strings.Builder{}
	sb.WriteString("records:\n")
	writeRecordsYAMLNode(&sb, root, 1)
	return sb.String()
}

func writeRecordsYAMLNode(sb *strings.Builder, node *recordsYAMLNode, depth int) {
	keys := make([]string, 0, len(node.children))
	for key := range node.children {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	indent := strings.Repeat("  ", depth)
	for _, key := range keys {
		child := node.children[key]
		sb.WriteString(indent + recordsYAMLKey(key) + ":")
		if len(child.children) == 0 {
			sb.WriteString(" " + child.val + "\n")
			continue
		}
		sb.WriteString("\n")
		writeRecordsYAMLNode(sb, child, depth+1)
	}
}
