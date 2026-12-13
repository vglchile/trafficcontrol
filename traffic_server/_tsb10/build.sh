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
# SPDX-License-Identifier: Apache-2.0
#
# Builds an Apache Traffic Server 10.x RPM inside the _tsb10 builder image.
# Expected mounts:
#   /rpmbuilddir/SOURCES/src       ATS git checkout (full history, at a release tag)
#   /opt/src/astats_over_http      Traffic Control astats_over_http plugin source
#   /rpmbuilddir/RPMS/x86_64       output directory for the RPM
# Optional environment: TC_COMMIT (Traffic Control commit used in the RPM release).

set -eo pipefail

die() {
	{ test -n "$*" && echo "$*"; exit 1; } >&2
}

setowner() {
	own="$(stat -c%u:%g "$1")"
	shift
	chown -R "${own}" "$@"
}
trap 'exit_code=$?; setowner /rpmbuilddir/RPMS/x86_64 /rpmbuilddir/RPMS/x86_64; exit $exit_code' EXIT;

SRC=/rpmbuilddir/SOURCES/src
[ -d "$SRC/.git" ] || die "No ATS git checkout mounted at $SRC."

# The checkout is owned by the host user; let git (used by the spec) read it.
git config --global --add safe.directory '*'

# Build astats_over_http in-tree. ATS 10 only ships a C++ plugin API, so the
# C source is compiled as C++ (it is written to build either way).
rm -rf "$SRC/plugins/astats_over_http"
mkdir -p "$SRC/plugins/astats_over_http"
cp /opt/src/astats_over_http/astats_over_http.c "$SRC/plugins/astats_over_http/astats_over_http.cc"
cat > "$SRC/plugins/astats_over_http/CMakeLists.txt" <<'CMAKE'
add_atsplugin(astats_over_http astats_over_http.cc)
verify_global_plugin(astats_over_http)
CMAKE
grep -q '^add_subdirectory(astats_over_http)' "$SRC/plugins/CMakeLists.txt" ||
	echo 'add_subdirectory(astats_over_http)' >> "$SRC/plugins/CMakeLists.txt"

# Patch the trafficserver systemd service, as done for ATS 9: send output to
# traffic.out and wait for disks (udev-settle) before starting.
service="$SRC/rc/trafficserver.service.in"
sed -i 's#^ExecStart=@exp_bindir@/traffic_server \$TS_DAEMON_ARGS#ExecStart=@exp_bindir@/traffic_server --bind_stdout @exp_logdir@/traffic.out --bind_stderr @exp_logdir@/traffic.out $TS_DAEMON_ARGS#' "$service"
sed -i 's#^After=network.target$#Wants=systemd-udev-settle.service\nAfter=network.target systemd-udev-settle.service#' "$service"
grep -q -- '--bind_stdout' "$service" || echo "WARNING: could not patch ExecStart in $service" >&2
grep -q 'systemd-udev-settle' "$service" || echo "WARNING: could not add udev-settle to $service" >&2

# C++20 compiler.
# shellcheck disable=SC1091
source /opt/rh/gcc-toolset-13/enable

rpm_defines=(--define "_topdir /rpmbuilddir")
if [ -n "${TC_COMMIT:-}" ]; then
	rpm_defines+=(--define "tc_commit ${TC_COMMIT}")
fi
rpmbuild -bb "${rpm_defines[@]}" /rpmbuilddir/SPECS/trafficserver.spec || die "Failed to build rpm."
