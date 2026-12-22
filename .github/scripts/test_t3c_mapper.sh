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
# Tests the mapper rules (the 'mapper_mode' Parameter of vgl_mapper.config and the 'mapper_map' Parameter of
# mapper_rules.config) on an Edge cache group whose parent is a Mid cache group: Edge -> Mid -> destination.
#
# For each cache with a directory in cache-config/testing/t3c-mapper/expected, t3c-generate is run on that fixture's
# configdata.json, with 'server' set to that cache and the 'mapper_map' Parameter set to the contents of
# mapper_rules.config. Each file in the cache's directory (remap.config, parent.config) must then be exactly what
# t3c-generate made, apart from its first line (the "DO NOT EDIT - Generated for ..." comment, which has a date) and
# trailing blank lines. See the fixture's README.md.
#
# The installed ATS is hidden from t3c-generate, so the 'package' 'trafficserver' Parameter decides the ATS version and
# the result is the same on any host. No ATS or Traffic Ops is needed.
#
# Usage: test_t3c_mapper.sh [path to t3c-generate]   (default: t3c-generate from the PATH)
# Requires: jq, diff.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
FIXTURE_DIR="${T3C_MAPPER_FIXTURE_DIR:-${REPO_DIR}/cache-config/testing/t3c-mapper}"
T3C_GENERATE="$(command -v "${1:-t3c-generate}" || true)"
WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT

[ -n "${T3C_GENERATE}" ] || { echo "::error::t3c-generate not found: ${1:-t3c-generate}"; exit 1; }
T3C_GENERATE="$(cd "$(dirname "${T3C_GENERATE}")" && pwd)/$(basename "${T3C_GENERATE}")"
for f in configdata.json mapper_rules.config expected; do
	[ -e "${FIXTURE_DIR}/${f}" ] || { echo "::error::fixture file missing: ${FIXTURE_DIR}/${f}"; exit 1; }
done

# The file's text without the generated comment on its first line, and without trailing blank lines.
normalize() {
	sed -e '1{/^# DO NOT EDIT - Generated for /d;}' | sed -e ':a' -e '/^\n*$/{$d;N;ba' -e '}'
}

failures=0
checked=0
for cache_dir in "${FIXTURE_DIR}"/expected/*/; do
	host="$(basename "${cache_dir}")"
	echo "::group::${host}"

	jq --arg host "${host}" --rawfile rules "${FIXTURE_DIR}/mapper_rules.config" '
		del(._comment)
		| .server = ([.servers[] | select(.hostName == $host)] | if length == 1 then .[0] else error("no single server " + $host + " in servers") end)
		| .server_parameters |= map(if .configFile == "mapper_rules.config" and .name == "mapper_map" then .value = $rules else . end)
		' "${FIXTURE_DIR}/configdata.json" >"${WORK}/${host}.in.json"

	if ! env PATH=/nonexistent "${T3C_GENERATE}" --dir /opt/trafficserver/etc/trafficserver --trafficserver-home=/nonexistent \
		<"${WORK}/${host}.in.json" >"${WORK}/${host}.out.json" 2>"${WORK}/${host}.err"; then
		echo "::error::${host}: t3c-generate failed"
		tail -n 50 "${WORK}/${host}.err"
		failures=$((failures + 1))
		echo "::endgroup::"
		continue
	fi
	grep -E '^WARNING' "${WORK}/${host}.err" | grep -i mapper || true

	for expected in "${cache_dir}"*; do
		name="$(basename "${expected}")"
		checked=$((checked + 1))
		if ! jq -e --arg name "${name}" 'any(.[]; .name == $name)' "${WORK}/${host}.out.json" >/dev/null; then
			echo "::error::${host}: ${name} was not generated"
			failures=$((failures + 1))
			continue
		fi
		jq -j --arg name "${name}" '.[] | select(.name == $name) | .text' "${WORK}/${host}.out.json" | normalize >"${WORK}/${host}.${name}"
		if diff -u --label "expected/${host}/${name}" --label "generated/${host}/${name}" \
			<(normalize <"${expected}") "${WORK}/${host}.${name}"; then
			echo "OK: ${host} ${name}"
		else
			echo "::error::${host}: ${name} is not what expected/${host}/${name} says (diff above)"
			failures=$((failures + 1))
		fi
	done
	echo "::endgroup::"
done

[ "${checked}" -gt 0 ] || { echo "::error::no expected files in ${FIXTURE_DIR}/expected"; exit 1; }
if [ "${failures}" -gt 0 ]; then
	echo "::error::${failures} of the mapper checks failed"
	exit 1
fi
echo "OK: all ${checked} mapper files are as expected"
