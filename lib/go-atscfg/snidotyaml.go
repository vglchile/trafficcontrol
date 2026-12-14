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
	"sort"
	"strconv"
	"strings"

	"github.com/apache/trafficcontrol/lib/go-tc"
)

const SNIDotYAMLFileName = "sni.yaml"

const ContentTypeSNIDotYAML = ContentTypeYAML
const LineCommentSNIDotYAML = LineCommentYAML

// SNIDotYAMLOpts contains settings to configure sni.yaml generation options.
type SNIDotYAMLOpts struct {
	// VerboseComments is whether to add informative comments to the generated file, about what was generated and why.
	// Note this does not include the header comment, which is configured separately with HdrComment.
	// These comments are human-readable and not guaranteed to be consistent between versions. Automating anything based on them is strongly discouraged.
	VerboseComments bool

	// HdrComment is the header comment to include at the beginning of the file.
	// This should be the text desired, without comment syntax (like # or //). The file's comment syntax will be added.
	// To omit the header comment, pass the empty string.
	HdrComment string

	// DefaultTLSVersions is the list of TLS versions to enable on delivery services with no Parameter.
	DefaultTLSVersions []TLSVersion

	// DefaultEnableH2 is whether to disable H2 on delivery services with no Parameter.
	DefaultEnableH2 bool

	// ATSMajorVersion is the major version of the ATS the file is generated for, or 0 if unknown,
	// which is generated for as before ATS 10. See ATSMajorVersionWithInstalled.
	//
	// ATS 10 removed the 'disable_h2' key and deprecated 'valid_tls_versions_in', so for ATS 10 and
	// later, 'http2' and 'valid_tls_version_min_in' and 'valid_tls_version_max_in' are generated instead.
	ATSMajorVersion int
}

func MakeSNIDotYAML(
	server *Server,
	dses []DeliveryService,
	dss []DeliveryServiceServer,
	dsRegexArr []tc.DeliveryServiceRegexes,
	tcParentConfigParams []tc.Parameter,
	cdn *tc.CDN,
	topologies []tc.Topology,
	cacheGroupArr []tc.CacheGroupNullable,
	serverCapabilities map[int]map[ServerCapability]struct{},
	dsRequiredCapabilities map[int]map[ServerCapability]struct{},
	opt *SNIDotYAMLOpts,
) (Cfg, error) {
	if opt == nil {
		opt = &SNIDotYAMLOpts{}
	}
	if len(opt.DefaultTLSVersions) == 0 {
		opt.DefaultTLSVersions = DefaultDefaultTLSVersions
	}

	sslDatas, warnings, err := GetServerSSLData(
		server,
		dses,
		dss,
		dsRegexArr,
		tcParentConfigParams,
		cdn,
		topologies,
		cacheGroupArr,
		serverCapabilities,
		dsRequiredCapabilities,
		opt.DefaultTLSVersions,
		opt.DefaultEnableH2,
	)
	if err != nil {
		return Cfg{}, makeErr(warnings, "getting ssl data: "+err.Error())
	}

	txt := ""
	if opt.HdrComment != "" {
		txt += makeHdrComment(opt.HdrComment)
	}

	txt += `sni:` + "\n"

	seenFQDNs := map[string]struct{}{}

	for _, sslData := range sslDatas {
		tlsVersionsATS := []string{}
		for _, tlsVersion := range sslData.TLSVersions {
			tlsVersionsATS = append(tlsVersionsATS, `'`+tlsVersionsToATS[tlsVersion]+`'`)
		}

		// The H2 and TLS versions settings of the delivery service, which ATS 10 reads from different keys.
		settingsTxt := "\n" + `  disable_h2: ` + strconv.FormatBool(!sslData.EnableH2)
		settingsTxt += "\n" + `  valid_tls_versions_in: [` + strings.Join(tlsVersionsATS, `,`) + `]`
		if opt.ATSMajorVersion >= ATS10MajorVersion {
			tlsTxt, tlsWarn := makeSNIDotYAMLTLSVersionsATS10(sslData.TLSVersions)
			if tlsWarn != "" {
				warnings = append(warnings, "ds '"+sslData.DSName+"' "+tlsWarn)
			}
			settingsTxt = "\n" + `  http2: ` + onOff(sslData.EnableH2) + "\n" + tlsTxt
		}

		for _, requestFQDN := range sslData.RequestFQDNs {
			// TODO let active DSes take precedence?
			if _, ok := seenFQDNs[requestFQDN]; ok {
				warnings = append(warnings, "ds '"+sslData.DSName+"' had the same FQDN '"+requestFQDN+"' as some other delivery service, skipping!")
				continue
			}
			seenFQDNs[requestFQDN] = struct{}{}

			dsTxt := "\n"
			if opt.VerboseComments {
				dsTxt += LineCommentYAML + ` ds '` + sslData.DSName + `'` + "\n"
			}
			dsTxt += `- fqdn: '` + requestFQDN + `'`
			dsTxt += settingsTxt

			txt += dsTxt + "\n"
		}
	}

	return Cfg{
		Text:        txt,
		ContentType: ContentTypeSNIDotYAML,
		LineComment: LineCommentSNIDotYAML,
		Warnings:    warnings,
	}, nil
}

// onOff returns 'on' if b, or 'off' otherwise, as the ATS 10 sni.yaml 'http2' key takes.
func onOff(b bool) string {
	if b {
		return `on`
	}
	return `off`
}

// tlsVersionRanks orders the TLS versions, oldest first.
var tlsVersionRanks = map[TLSVersion]int{
	TLSVersion1p0: 0,
	TLSVersion1p1: 1,
	TLSVersion1p2: 2,
	TLSVersion1p3: 3,
}

// makeSNIDotYAMLTLSVersionsATS10 returns the sni.yaml lines, without a trailing newline, which allow exactly
// the given TLS versions in ATS 10, and a warning if there is one.
//
// ATS 10 deprecated the 'valid_tls_versions_in' list, in favor of a minimum and maximum version. The two
// are the same if the versions are consecutive, which they nearly always are, so the new keys are used.
// If they aren't (for example, only TLS 1.1 and 1.3) a minimum and maximum would also allow the versions
// in between, which could weaken security, so the deprecated list, which ATS 10 still reads, is used.
func makeSNIDotYAMLTLSVersionsATS10(tlsVersions []TLSVersion) (string, string) {
	deprecatedTxt := func() string {
		versions := []string{}
		for _, tlsVersion := range tlsVersions {
			versions = append(versions, `'`+tlsVersionsToATS[tlsVersion]+`'`)
		}
		return `  valid_tls_versions_in: [` + strings.Join(versions, `,`) + `]`
	}

	ranks := []int{}
	seen := map[int]struct{}{}
	for _, tlsVersion := range tlsVersions {
		rank, ok := tlsVersionRanks[tlsVersion]
		if !ok {
			return deprecatedTxt(), "has unknown TLS version '" + string(tlsVersion) + "', using the deprecated ATS 10 'valid_tls_versions_in'"
		}
		if _, ok := seen[rank]; !ok {
			seen[rank] = struct{}{}
			ranks = append(ranks, rank)
		}
	}
	if len(ranks) == 0 {
		return deprecatedTxt(), ""
	}
	sort.Ints(ranks)

	for i := 1; i < len(ranks); i++ {
		if ranks[i] != ranks[i-1]+1 {
			return deprecatedTxt(), "has TLS versions which aren't consecutive, which valid_tls_version_min_in and valid_tls_version_max_in can't express, using the deprecated ATS 10 'valid_tls_versions_in'"
		}
	}

	versionAtRank := map[int]TLSVersion{}
	for tlsVersion, rank := range tlsVersionRanks {
		versionAtRank[rank] = tlsVersion
	}
	minVersion := tlsVersionsToATS[versionAtRank[ranks[0]]]
	maxVersion := tlsVersionsToATS[versionAtRank[ranks[len(ranks)-1]]]
	return `  valid_tls_version_min_in: '` + minVersion + `'` + "\n" + `  valid_tls_version_max_in: '` + maxVersion + `'`, ""
}
