#!/usr/bin/env bash

# Licensed to the Apache Software Foundation (ASF) under one
# or more contributor license agreements.  See the NOTICE file
# distributed with this work for additional information
# regarding copyright ownership.  The ASF licenses this file
# to you under the Apache License, Version 2.0 (the
# "License"); you may not use this file except in compliance
# with the License.  You may obtain a copy of the License at
#
#   http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing,
# software distributed under the License is distributed on an
# "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
# KIND, either express or implied.  See the License for the
# specific language governing permissions and limitations
# under the License.
#
# Tests the config files whose content depends on the ATS version, which need delivery services to have any
# content to depend on: hdr_rw_*.config, remap.config and parent.config.
#
# t3c-generate is run on the fixture with delivery services (cache-config/testing/t3c-generate, see its README.md),
# on a host (a Rocky Linux container) with ATS installed from an RPM, and the files are checked against the rules in
# delivery-services-expected.json for the ATS version t3c should generate for:
#   - the installed ATS, if t3c can find it, whatever the 'package' 'trafficserver' Parameter says, and
#   - otherwise, the Parameter (a missing one counts as ATS 5).
#
# Run as root, after the t3c binaries are in the PATH and the ATS RPM is installed.
# Requires: jq, python3.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
FIXTURE_DIR="${T3C_FIXTURE_DIR:-${REPO_DIR}/cache-config/testing/t3c-generate}"
TS=/opt/trafficserver
CONF_DIR="${TS}/etc/trafficserver"
WORK="$(mktemp -d)"

cleanup() {
	local rc=$?
	if [ ${rc} -ne 0 ]; then
		echo "::group::t3c-generate logs"
		local f
		for f in "${WORK}"/*.err; do
			if [ -f "$f" ]; then
				echo "===== $f"
				tail -n 100 "$f"
			fi
		done
		echo "::endgroup::"
	fi
	rm -rf "${WORK}"
	exit ${rc}
}
trap cleanup EXIT

fail() {
	echo "::error::$*"
	exit 1
}

# make_input VERSION
# The ConfigData for t3c-generate: the fixture skeleton, with the delivery services fixture added (each of its arrays is
# appended to the skeleton's), and the 'package' 'trafficserver' Parameter set to VERSION, or left out if 'absent'.
make_input() {
	local version="$1"
	jq \
		--slurpfile extra "${FIXTURE_DIR}/delivery-services.json" \
		--arg version "${version}" \
		'
		reduce (($extra[0] | del(._comment)) | to_entries[]) as $e (.; .[$e.key] = ((.[$e.key] // []) + $e.value))
		| .server_parameters |= (
			map(select((.configFile == "package" and .name == "trafficserver") | not))
			+ (if $version == "absent" then []
			   else [{configFile: "package", name: "trafficserver", value: $version, secure: false, profiles: ["ATS_EDGE_TIER_CACHE"]}] end)
		)
		' "${FIXTURE_DIR}/configdata.json"
}

for f in configdata.json delivery-services.json delivery-services-expected.json; do
	test -f "${FIXTURE_DIR}/${f}" || fail "fixture file missing: ${FIXTURE_DIR}/${f}"
done

echo "::group::Installed ATS"
ats_version="$(rpm -q --qf '%{VERSION}' trafficserver 2>/dev/null || true)"
if ! grep -qE '^[0-9]+\.[0-9]+\.[0-9]+' <<<"${ats_version}"; then
	ats_version="$("${TS}/bin/traffic_server" -V 2>&1 | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -n1 || true)"
fi
[ -n "${ats_version}" ] || fail "could not read the installed ATS version"
ats_major="${ats_version%%.*}"
echo "installed ATS ${ats_version} (major ${ats_major})"
echo "::endgroup::"

# run_case NAME VERSION EFFECTIVE_ATS [command...]
# Generates from the fixture, with the Parameter set to VERSION, using the command (default t3c-generate), and checks the
# files against the rules for ATS major version EFFECTIVE_ATS.
run_case() {
	local name="$1" version="$2" effective="$3"
	shift 3
	local cmd=("$@")
	if [ ${#cmd[@]} -eq 0 ]; then
		cmd=(t3c-generate)
	fi
	local base="${WORK}/${name}"

	echo "::group::${name}: Parameter '${version}', expecting the files for ATS ${effective}"
	make_input "${version}" >"${base}.in.json"
	"${cmd[@]}" --dir "${CONF_DIR}" -v <"${base}.in.json" >"${base}.out.json" 2>"${base}.err" ||
		fail "${name}: t3c-generate failed: $(tail -n 20 "${base}.err")"
	python3 "${SCRIPT_DIR}/check_t3c_files.py" \
		--generated "${base}.out.json" \
		--expected "${FIXTURE_DIR}/delivery-services-expected.json" \
		--ats-version "${effective}" || fail "${name}: the generated files are wrong for ATS ${effective}"
	echo "::endgroup::"
}

# 1. The installed ATS decides, whatever the Parameter says.
if [ "${ats_major}" -ge 10 ]; then
	versions=("10.2.1" "absent" "9.1.4" "8.1.0")
else
	versions=("9.1.4" "absent" "10.2.1" "8.1.0")
fi
for version in "${versions[@]}"; do
	run_case "installed-${ats_major}-param-${version}" "${version}" "${ats_major}"
done

# 2. If the installed ATS can't be found (here, by pointing at no ATS and hiding rpm), the Parameter decides, as it always has.
no_ats=(env PATH=/nonexistent "$(command -v t3c-generate)" --trafficserver-home=/nonexistent)
run_case "unknown-installed-param-9" "9.1.4" 9 "${no_ats[@]}"
run_case "unknown-installed-param-8" "8.1.0" 8 "${no_ats[@]}"
run_case "unknown-installed-no-param" "absent" 5 "${no_ats[@]}"

echo "OK: the files which depend on the ATS version are right for ATS ${ats_major}, and for the versions of the Parameter"
