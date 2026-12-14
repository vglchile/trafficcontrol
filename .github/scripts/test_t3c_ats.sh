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
# Tests t3c on a host (a Rocky Linux container) with ATS installed from an RPM.
# Run as root, after the t3c binaries are in the PATH and the ATS RPM is installed.
#
# t3c-generate is run on a fixture, with no Traffic Ops, and:
#  1. checks which ATS records file is generated (records.yaml for ATS 10,
#     records.config for ATS 9) whatever the Profile 'package' 'trafficserver'
#     Parameter says, and that its content is right,
#  2. deploys the generated records file and starts the real traffic_server on
#     it, which only works if ATS parsed it.
#
# The fixture is JSON, in T3C_FIXTURE_DIR (default cache-config/testing/t3c-generate),
# and can be changed freely. See its README.md. Requires: jq, python3 with PyYAML, curl.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
FIXTURE_DIR="${T3C_FIXTURE_DIR:-${REPO_DIR}/cache-config/testing/t3c-generate}"
TS=/opt/trafficserver
CONF_DIR="${TS}/etc/trafficserver"
WORK="$(mktemp -d)"
ts_pid=""

T3C_BINARIES=(t3c t3c-apply t3c-check t3c-check-refs t3c-check-reload t3c-diff t3c-generate t3c-preprocess t3c-request t3c-update)

dump_logs() {
	echo "::group::Logs"
	local f
	for f in "${WORK}/ts.out" "${TS}/var/log/trafficserver/traffic.out" "${TS}/var/log/trafficserver/diags.log" "${TS}/var/log/trafficserver/error.log" "${WORK}"/*.err; do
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

# make_input VERSION [start]
# Prints the ConfigData for t3c-generate: the fixture skeleton, with the records.config Parameters added.
# VERSION is the value of the 'package' 'trafficserver' Parameter, or 'absent' to omit it.
# With 'start', the start-overrides.json values replace those of the same records, so that ATS can start in a container.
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

echo "::group::Environment"
echo "fixture: ${FIXTURE_DIR}"
for f in configdata.json records-params.json start-overrides.json ats10-expected.json; do
	test -f "${FIXTURE_DIR}/${f}" || fail "fixture file missing: ${FIXTURE_DIR}/${f}"
done
cat /etc/redhat-release
echo "::endgroup::"

echo "::group::t3c binaries"
for bin in "${T3C_BINARIES[@]}"; do
	path="$(command -v "${bin}")" || fail "${bin} is not in the PATH"
	head -c 4 "${path}" | grep -q 'ELF' || fail "${path} is not an executable binary"
	echo "${bin}: ${path}"
done
t3c-generate --version
t3c-preprocess --version
echo "::endgroup::"

echo "::group::Installed ATS"
ats_banner="$("${TS}/bin/traffic_server" -V 2>&1 || true)"
echo "${ats_banner}"
# The RPM version is exact (the ATS 9 banner runs the version and the RPM release together, e.g. 9.1.41.b57f9334).
ats_version="$(rpm -q --qf '%{VERSION}' trafficserver 2>/dev/null || true)"
if ! grep -qE '^[0-9]+\.[0-9]+\.[0-9]+' <<<"${ats_version}"; then
	ats_version="$(grep -oE '[0-9]+\.[0-9]+\.[0-9]+' <<<"${ats_banner}" | head -n1 || true)"
fi
[ -n "${ats_version}" ] || fail "could not read the ATS version from the trafficserver RPM or 'traffic_server -V'"
ats_major="${ats_version%%.*}"
if [ "${ats_major}" -ge 10 ]; then
	expect_file=records.yaml
	versions=("10.2.1" "absent" "9.1.4")
else
	expect_file=records.config
	versions=("9.1.4" "absent" "10.2.1")
fi
echo "installed ATS ${ats_version} (major ${ats_major}): t3c must generate ${expect_file}"
echo "::endgroup::"

# Whether t3c-generate can find the installed ATS. False for the cases which hide it, so only the Parameter decides.
INSTALLED_KNOWN=true

# check_logging_root GENERATED_JSON VERSION
# logging.yaml has the 'logging:' root node from ATS 9. The installed ATS decides if it is known, whatever the
# 'package' 'trafficserver' Parameter says, even if it is missing (which counts as ATS 5). If the installed
# ATS isn't known, the Parameter decides.
check_logging_root() {
	local generated="$1" version="$2" effective=5 expect_root=false
	if [ "${INSTALLED_KNOWN}" = true ]; then
		effective="${ats_major}"
	elif [ "${version}" != absent ]; then
		effective="${version%%.*}"
	fi
	if [ "${effective}" -ge 9 ]; then
		expect_root=true
	fi
	if [ "${expect_root}" = true ]; then
		jq -r '.[] | select(.name == "logging.yaml") | .text' "${generated}" | grep -q '^logging:' ||
			fail "logging.yaml is missing, or has no 'logging:' root node, for Parameter '${version}'"
		echo "logging.yaml has the 'logging:' root node"
	fi
}

# run_case NAME VERSION EXPECT_FILE EXPECT_OVERRIDE_WARNING [command...]
# Generates from the fixture, with the given Parameter version, using the command (default t3c-generate), and checks the result.
run_case() {
	local name="$1" version="$2" expect="$3" expect_warning="$4"
	shift 4
	local cmd=("$@")
	if [ ${#cmd[@]} -eq 0 ]; then
		cmd=(t3c-generate)
	fi
	local base="${WORK}/${name}"

	echo "::group::${name}: Parameter '${version}', expecting ${expect}"
	make_input "${version}" >"${base}.in.json"
	"${cmd[@]}" --dir "${CONF_DIR}" -v <"${base}.in.json" >"${base}.out.json" 2>"${base}.err" ||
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
	# Any difference between the Parameter (a missing one counts as ATS 5) and the installed ATS is warned about.
	local param_major=5 expect_mismatch=false mismatch=false
	if [ "${version}" != absent ]; then
		param_major="${version%%.*}"
	fi
	if [ "${INSTALLED_KNOWN}" = true ] && [ "${param_major}" != "${ats_major}" ]; then
		expect_mismatch=true
	fi
	if grep -q 'is installed, generating the ATS' "${base}.err"; then
		mismatch=true
	fi
	[ "${mismatch}" = "${expect_mismatch}" ] ||
		fail "${name}: expected the 'Parameter differs from the installed ATS' warning to be ${expect_mismatch}, actual ${mismatch}"

	check_logging_root "${base}.out.json" "${version}"
	echo "t3c-generate warnings: $(grep -c . "${base}.err" || true) lines"
	echo "::endgroup::"
}

# 1. The installed ATS decides the records file, whatever the Parameter says.
for version in "${versions[@]}"; do
	param_is_yaml=false
	if [ "${version}" != "absent" ] && [ "${version%%.*}" -ge 10 ]; then
		param_is_yaml=true
	fi
	host_is_yaml=false
	if [ "${ats_major}" -ge 10 ]; then
		host_is_yaml=true
	fi
	warning=false
	if [ "${param_is_yaml}" != "${host_is_yaml}" ]; then
		warning=true
	fi
	run_case "installed-${ats_major}-param-${version}" "${version}" "${expect_file}" "${warning}"
done

# 2. If the installed ATS can't be found (here, by pointing at no ATS and hiding rpm), the Parameter decides, as before.
no_ats=(env PATH=/nonexistent "$(command -v t3c-generate)" --trafficserver-home=/nonexistent)
INSTALLED_KNOWN=false
run_case "unknown-installed-param-10" "10.2.1" records.yaml false "${no_ats[@]}"
run_case "unknown-installed-param-9" "9.1.4" records.config false "${no_ats[@]}"
INSTALLED_KNOWN=true

# 3. ATS is found through the RPM database if its bin/traffic_server isn't where it is looked for.
run_case "rpm-fallback" "absent" "${expect_file}" "$([ "${ats_major}" -ge 10 ] && echo true || echo false)" t3c-generate --trafficserver-home=/nonexistent

echo "::group::Deploy the generated records file and start ATS"
version_for_start="${ats_version}"
make_input "${version_for_start}" start >"${WORK}/start.in.json"
t3c-generate --dir "${CONF_DIR}" -v <"${WORK}/start.in.json" >"${WORK}/start.gen.json" 2>"${WORK}/start.err" ||
	fail "t3c-generate failed for the ATS start: $(tail -n 20 "${WORK}/start.err")"
jq -n --slurpfile data "${WORK}/start.in.json" --slurpfile files "${WORK}/start.gen.json" '{data: $data[0], files: $files[0]}' |
	t3c-preprocess >"${WORK}/start.pre.json" 2>"${WORK}/preprocess.err" ||
	fail "t3c-preprocess failed: $(tail -n 20 "${WORK}/preprocess.err")"

# Only the records file is deployed: the other files are the ATS RPM's defaults, and are not what is tested here.
rm -f "${CONF_DIR}/records.config" "${CONF_DIR}/records.yaml"
records_dir="$(jq -r --arg name "${expect_file}" '.[] | select(.name == $name) | .path' "${WORK}/start.pre.json")"
[ -n "${records_dir}" ] || fail "t3c did not generate ${expect_file}"
mkdir -p "${records_dir}"
jq -r --arg name "${expect_file}" '.[] | select(.name == $name) | .text' "${WORK}/start.pre.json" >"${records_dir}/${expect_file}"
echo "deployed ${records_dir}/${expect_file} ($(wc -l <"${records_dir}/${expect_file}") lines)"
[ "${expect_file}" = records.yaml ] && [ -e "${CONF_DIR}/records.config" ] && fail "ATS 10 refuses to start with a records.config"

# The generated plugin.config and remap.config must only refer to plugins and files which exist.
for name in plugin.config remap.config; do
	jq -r --arg name "${name}" '.[] | select(.name == $name) | .text' "${WORK}/start.pre.json" >"${WORK}/${name}"
	if [ -s "${WORK}/${name}" ]; then
		t3c-check-refs -c "${CONF_DIR}" -p "${TS}/libexec/trafficserver" "${WORK}/${name}" || fail "t3c-check-refs failed for ${name}"
	fi
done

port="$(jq -r '.["proxy.config.http.server_ports"] | sub("^STRING "; "") | split(" ")[0] | split(":")[0]' "${FIXTURE_DIR}/start-overrides.json")"
[ -n "${port}" ] && [ "${port}" != null ] || fail "start-overrides.json must set proxy.config.http.server_ports"

"${TS}/bin/traffic_server" >"${WORK}/ts.out" 2>&1 &
ts_pid=$!

code=000
for _ in $(seq 1 60); do
	if ! kill -0 "${ts_pid}" 2>/dev/null; then
		fail "traffic_server exited early"
	fi
	code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${port}/" || true)"
	[ "${code}" != 000 ] && break
	sleep 2
done
echo "GET http://127.0.0.1:${port}/ -> HTTP ${code}"
[ "${code}" != 000 ] || fail "traffic_server never answered on port ${port}, the port set by the generated records file"

# ATS answers on 8080 if it used its defaults instead of the generated file.
default_code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:8080/" || true)"
[ "${default_code}" = 000 ] || fail "traffic_server answered on its default port 8080: it did not use the generated records file"

kill "${ts_pid}" 2>/dev/null || true
wait "${ts_pid}" 2>/dev/null || true
ts_pid=""
echo "::endgroup::"

echo "OK: t3c generates ${expect_file} for the installed ATS ${ats_version}, and ATS runs on it"
