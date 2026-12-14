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
# Tests t3c across an in-place ATS 9 -> ATS 10 upgrade of one host (a Rocky Linux container),
# with the real RPMs, in the order t3c-apply works in when a Profile moves to ATS 10:
#
#   1. ATS 9 is installed. t3c generates records.config, and ATS 9 starts on it.
#   2. The Profile's 'package' 'trafficserver' Parameter now says ATS 10, but the package is
#      not upgraded yet. t3c must still generate records.config, which is all ATS 9 reads.
#   3. The ATS 10 RPM is installed over ATS 9. No records.config may be left behind, because
#      ATS 10 refuses to start with one.
#   4. t3c generates records.yaml, and ATS 10 starts on it. t3c also must, if the Profile
#      still says ATS 9 (it is updated after the package), generate records.yaml.
#
# Run as root, after the t3c binaries are in the PATH, with the environment variables
# FROM_URL and TO_URL set to the ATS 9 and ATS 10 RPMs, and optionally FROM_TAG and TO_TAG,
# the names of the releases they came from.
# The fixture is the same as test_t3c_ats.sh uses: see cache-config/testing/t3c-generate/README.md.
# Requires: jq, python3 with PyYAML, curl.

set -euo pipefail

: "${FROM_URL:?FROM_URL, the URL of the ATS 9 RPM, must be set}"
: "${TO_URL:?TO_URL, the URL of the ATS 10 RPM, must be set}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
FIXTURE_DIR="${T3C_FIXTURE_DIR:-${REPO_DIR}/cache-config/testing/t3c-generate}"
TS=/opt/trafficserver
CONF_DIR="${TS}/etc/trafficserver"
WORK="$(mktemp -d)"
ts_pid=""

dump_logs() {
	echo "::group::Logs"
	local f
	for f in "${WORK}"/*.ts.out "${TS}/var/log/trafficserver/traffic.out" "${TS}/var/log/trafficserver/diags.log" "${TS}/var/log/trafficserver/error.log" "${WORK}"/*.err; do
		if [ -f "$f" ]; then
			echo "===== $f"
			tail -n 150 "$f"
		fi
	done
	echo "::endgroup::"
}

cleanup() {
	local rc=$?
	if [ -n "${ts_pid}" ]; then
		kill "${ts_pid}" 2>/dev/null || true
	fi
	if [ ${rc} -ne 0 ]; then
		dump_logs
	fi
	rm -rf "${WORK}"
	exit ${rc}
}
trap cleanup EXIT

fail() {
	echo "::error::$*"
	exit 1
}

# make_input VERSION [start]: see test_t3c_ats.sh.
# The ConfigData for t3c-generate: the fixture skeleton plus its records.config Parameters, with the
# 'package' 'trafficserver' Parameter set to VERSION (or left out if 'absent'), and, with 'start', the start-only overrides.
make_input() {
	local version="$1" mode="${2:-}"
	jq \
		--slurpfile params "${FIXTURE_DIR}/records-params.json" \
		--slurpfile overrides "${FIXTURE_DIR}/start-overrides.json" \
		--arg version "${version}" \
		--arg mode "${mode}" \
		'
		($params[0] | map(
			if $mode == "start" and (.name | test("^(CONFIG|LOCAL) "))
				and ($overrides[0][(.name | sub("^(CONFIG|LOCAL) "; ""))] != null)
			then .value = $overrides[0][(.name | sub("^(CONFIG|LOCAL) "; ""))]
			else . end
		)) as $records
		| .server_parameters |= (
			map(select((.configFile == "package" and .name == "trafficserver") | not))
			+ (if $version == "absent" then []
			   else [{configFile: "package", name: "trafficserver", value: $version, secure: false, profiles: ["ATS_EDGE_TIER_CACHE"]}] end)
			+ $records
		)
		' "${FIXTURE_DIR}/configdata.json"
}

installed_major() {
	local version
	version="$(rpm -q --qf '%{VERSION}' trafficserver)" || fail "trafficserver is not installed"
	echo "${version%%.*}"
}

# run_case NAME PARAMETER_VERSION EXPECT_FILE EXPECT_OVERRIDE_WARNING
# Runs t3c-generate with the Profile's ATS version Parameter set to PARAMETER_VERSION, and checks what it generated.
run_case() {
	local name="$1" version="$2" expect="$3" expect_warning="$4"
	local base="${WORK}/${name}"

	echo "::group::${name}: installed ATS $(installed_major), Parameter '${version}', expecting ${expect}"
	make_input "${version}" >"${base}.in.json"
	t3c-generate --dir "${CONF_DIR}" -v <"${base}.in.json" >"${base}.out.json" 2>"${base}.err" ||
		fail "${name}: t3c-generate failed: $(tail -n 20 "${base}.err")"

	python3 "${SCRIPT_DIR}/check_t3c_records.py" \
		--generated "${base}.out.json" \
		--params "${FIXTURE_DIR}/records-params.json" \
		--expected "${FIXTURE_DIR}/ats10-expected.json" \
		--expect-file "${expect}" || fail "${name}: the generated ${expect} is wrong"

	local warned=false
	if grep -q 'the installed ATS is version' "${base}.err"; then
		warned=true
	fi
	[ "${warned}" = "${expect_warning}" ] ||
		fail "${name}: expected the 'installed ATS overrides the Parameter' warning to be ${expect_warning}, actual ${warned}"
	echo "::endgroup::"
}

port="$(jq -r '.["proxy.config.http.server_ports"] | sub("^STRING "; "") | split(" ")[0] | split(":")[0]' "${FIXTURE_DIR}/start-overrides.json")"
[ -n "${port}" ] && [ "${port}" != null ] || fail "start-overrides.json must set proxy.config.http.server_ports"

stop_ats() {
	if [ -n "${ts_pid}" ]; then
		kill "${ts_pid}" 2>/dev/null || true
		wait "${ts_pid}" 2>/dev/null || true
		ts_pid=""
	fi
	local _
	for _ in $(seq 1 20); do
		if [ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${port}/" || true)" = 000 ]; then
			return 0
		fi
		sleep 1
	done
	fail "traffic_server still answers on port ${port} after being stopped"
}

# start_ats NAME PARAMETER_VERSION EXPECT_FILE
# Generates the config as t3c-apply would, deploys the generated records file, and starts the real traffic_server on it.
# Nothing else is removed from the ATS config directory, as t3c doesn't remove files either.
start_ats() {
	local name="$1" version="$2" expect="$3"
	local base="${WORK}/${name}-start"

	echo "::group::${name}: deploy ${expect} and start ATS $(installed_major)"
	make_input "${version}" start >"${base}.in.json"
	t3c-generate --dir "${CONF_DIR}" -v <"${base}.in.json" >"${base}.gen.json" 2>"${base}.err" ||
		fail "${name}: t3c-generate failed: $(tail -n 20 "${base}.err")"
	jq -n --slurpfile data "${base}.in.json" --slurpfile files "${base}.gen.json" '{data: $data[0], files: $files[0]}' |
		t3c-preprocess >"${base}.pre.json" 2>"${base}.preprocess.err" ||
		fail "${name}: t3c-preprocess failed: $(tail -n 20 "${base}.preprocess.err")"

	local records_dir
	records_dir="$(jq -r --arg name "${expect}" '.[] | select(.name == $name) | .path' "${base}.pre.json")"
	[ -n "${records_dir}" ] || fail "${name}: t3c did not generate ${expect}"
	mkdir -p "${records_dir}"
	jq -r --arg name "${expect}" '.[] | select(.name == $name) | .text' "${base}.pre.json" >"${records_dir}/${expect}"
	echo "deployed ${records_dir}/${expect}; the records files now in ${CONF_DIR}:"
	ls -l "${CONF_DIR}"/records.* || true

	"${TS}/bin/traffic_server" >"${WORK}/${name}.ts.out" 2>&1 &
	ts_pid=$!

	local code=000 _
	for _ in $(seq 1 60); do
		if ! kill -0 "${ts_pid}" 2>/dev/null; then
			fail "${name}: traffic_server exited early"
		fi
		code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${port}/" || true)"
		[ "${code}" != 000 ] && break
		sleep 2
	done
	echo "GET http://127.0.0.1:${port}/ -> HTTP ${code}"
	[ "${code}" != 000 ] || fail "${name}: traffic_server never answered on port ${port}, the port set by the generated records file"

	# ATS answers on 8080 if it used its defaults instead of the generated file.
	[ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:8080/" || true)" = 000 ] ||
		fail "${name}: traffic_server answered on its default port 8080: it did not use the generated records file"

	stop_ats
	echo "::endgroup::"
}

echo "::group::Environment"
for f in configdata.json records-params.json start-overrides.json ats10-expected.json; do
	test -f "${FIXTURE_DIR}/${f}" || fail "fixture file missing: ${FIXTURE_DIR}/${f}"
done
cat /etc/redhat-release
echo "from ${FROM_TAG:-?}: ${FROM_URL}"
echo "to   ${TO_TAG:-?}: ${TO_URL}"
echo "::endgroup::"

echo "::group::Stub systemctl"
# There is no systemd in the container. Upgrading runs the old package's %preun, which does 'systemctl stop',
# and the failure of that would fail the upgrade. The packages' systemd calls aren't what is tested here.
if [ -e /usr/bin/systemctl ] && [ ! -e /usr/bin/systemctl.real ]; then
	mv /usr/bin/systemctl /usr/bin/systemctl.real
fi
printf '#!/bin/sh\nexit 0\n' >/usr/bin/systemctl
chmod 0755 /usr/bin/systemctl
echo "::endgroup::"

# 1. ATS 9
echo "::group::Install ATS 9"
curl -fsSL --retry 3 -o "${WORK}/from.rpm" "${FROM_URL}"
dnf install -y "${WORK}/from.rpm"
rpm -q trafficserver
[ "$(installed_major)" = 9 ] || fail "expected the FROM_URL RPM to be ATS 9, actual ATS $(installed_major)"
echo "::endgroup::"

run_case before-profile-9 "9.1.4" records.config false
start_ats before-profile-9 "9.1.4" records.config

# 2. The Profile moves to ATS 10 before the package is upgraded.
run_case before-profile-10 "10.2.1" records.config true

# 3. The upgrade
echo "::group::Upgrade to ATS 10"
curl -fsSL --retry 3 -o "${WORK}/to.rpm" "${TO_URL}"
from_evr="$(rpm -q --qf '%{EPOCH}:%{VERSION}-%{RELEASE}' trafficserver)"
to_evr="$(rpm -qp --qf '%{EPOCH}:%{VERSION}-%{RELEASE}' "${WORK}/to.rpm")"
echo "upgrading trafficserver ${from_evr} -> ${to_evr}"
from_epoch="${from_evr%%:*}"
to_epoch="${to_evr%%:*}"
if [ "${to_epoch}" -lt "${from_epoch}" ] 2>/dev/null; then
	echo "::warning::The ATS 10 RPM has a lower epoch (${to_epoch}) than the ATS 9 RPM (${from_epoch}), so yum sees going from ATS 9 to ATS 10 as a downgrade."
fi
dnf install -y "${WORK}/to.rpm" || true
if [ "$(installed_major)" != 10 ]; then
	echo "dnf install did not upgrade the package, trying a downgrade, which is what yum thinks it is"
	dnf downgrade -y "${WORK}/to.rpm"
fi
[ "$(installed_major)" = 10 ] || fail "ATS 10 is not installed after the upgrade"
rpm -q trafficserver
echo "the records files in ${CONF_DIR} after the upgrade:"
ls -l "${CONF_DIR}"/records.* || true
if [ -e "${CONF_DIR}/records.config" ]; then
	fail "records.config is still in ${CONF_DIR} after the ATS 9 -> ATS 10 upgrade, and ATS 10 refuses to start with one. Something has to remove it: the ATS 10 RPM, or t3c."
fi
echo "::endgroup::"

# 4. ATS 10 is installed.
run_case after-profile-10 "10.2.1" records.yaml false
start_ats after-profile-10 "10.2.1" records.yaml

# The Profile is updated after the package: until then, it still says ATS 9.
run_case after-profile-9 "9.1.4" records.yaml true

echo "OK: t3c generates the records file the installed ATS reads, before, during and after the ATS 9 -> ATS 10 upgrade"
