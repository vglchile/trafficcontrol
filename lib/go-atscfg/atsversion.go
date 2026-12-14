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
	"strconv"

	"github.com/apache/trafficcontrol/lib/go-tc"
)

// ATS10MajorVersion is the major version of ATS 10, the first version whose
// config files t3c generates differently from ATS 9 in some places.
const ATS10MajorVersion = 10

// ATSMajorVersionWithInstalled returns the ATS major version to generate the
// config files for, and any warnings.
//
// If the major version of the ATS installed on the host is known, it is that,
// because the files must be ones the installed ATS reads, whatever the Profile
// says. Otherwise it is the version of the Profile's 'package' 'trafficserver'
// Parameter, as getATSMajorVersion returns it.
//
// If the two differ, which includes the Parameter being missing, a warning is returned.
//
// installedATSMajorVersion is 0 if the installed version isn't known.
func ATSMajorVersionWithInstalled(serverParams []tc.Parameter, installedATSMajorVersion int) (int, []string) {
	paramMajorVer, warnings := getATSMajorVersion(serverParams)
	majorVer, warning := atsMajorVersionWithInstalled(paramMajorVer, installedATSMajorVersion)
	if warning != "" {
		warnings = append(warnings, warning)
	}
	return majorVer, warnings
}

// atsMajorVersionWithInstalled returns the ATS major version to generate for,
// given the version of the Profile Parameter and the installed ATS version
// (0 if unknown), and a warning if the installed version was used and differs
// from the Profile's. See ATSMajorVersionWithInstalled.
func atsMajorVersionWithInstalled(paramMajorVer int, installedATSMajorVersion int) (int, string) {
	if installedATSMajorVersion <= 0 {
		return paramMajorVer, ""
	}
	if installedATSMajorVersion == paramMajorVer {
		return installedATSMajorVersion, ""
	}
	return installedATSMajorVersion, "the Profile 'package' 'trafficserver' Parameter is for ATS " + strconv.Itoa(paramMajorVer) + " (or is missing), but ATS " + strconv.Itoa(installedATSMajorVersion) + " is installed, generating the ATS " + strconv.Itoa(installedATSMajorVersion) + " version of this config"
}
