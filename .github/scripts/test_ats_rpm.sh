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
# Install-tests a trafficserver RPM on a fresh EL (Rocky Linux) host/container.
# Run as root.
#
# Usage: test_ats_rpm.sh <trafficserver rpm> [--expect-bundled-openssl]

set -euo pipefail

rpm_file="${1:?usage: $0 <trafficserver rpm> [--expect-bundled-openssl]}"
expect_bundled_openssl="${2:-}"
TS=/opt/trafficserver
ts_pid=""

dump_logs() {
	echo "::group::ATS logs"
	for f in "$TS"/var/log/trafficserver/traffic.out "$TS"/var/log/trafficserver/diags.log "$TS"/var/log/trafficserver/error.log /tmp/traffic_server.out; do
		[ -f "$f" ] && { echo "===== $f"; tail -n 200 "$f"; }
	done
	echo "::endgroup::"
}
cleanup() {
	rc=$?
	[ $rc -ne 0 ] && dump_logs
	[ -n "$ts_pid" ] && kill "$ts_pid" 2>/dev/null || true
	exit $rc
}
trap cleanup EXIT

el="$(rpm -E '%{rhel}')"
echo "Testing $(basename "$rpm_file") on EL${el} ($(cat /etc/redhat-release))"

echo "::group::Install"
dnf install -y 'dnf-command(config-manager)' epel-release
if [ "$el" -ge 9 ]; then
	dnf config-manager --set-enabled crb
else
	dnf config-manager --set-enabled powertools
fi
# There is no systemd in the container: the %post systemctl calls only warn.
dnf install -y "$rpm_file"
rpm -qi trafficserver
echo "::endgroup::"

echo "::group::Binaries and libraries"
"$TS/bin/traffic_server" -V
"$TS/bin/traffic_layout" info
test -f "$TS/libexec/trafficserver/astats_over_http.so" || { echo "astats_over_http.so missing"; exit 1; }
test -f /usr/lib/systemd/system/trafficserver.service || { echo "systemd unit missing"; exit 1; }
ldd "$TS/bin/traffic_server" | tee /tmp/ldd.txt
if grep -q 'not found' /tmp/ldd.txt; then
	echo "traffic_server has unresolved libraries"; exit 1
fi
if [ "$expect_bundled_openssl" = "--expect-bundled-openssl" ]; then
	grep -E 'libssl\.so.* => /opt/trafficserver/openssl/lib/' /tmp/ldd.txt ||
		{ echo "traffic_server is not using the bundled OpenSSL"; exit 1; }
fi
echo "::endgroup::"

echo "::group::Run traffic_server and query astats"
echo "astats_over_http.so" >> "$TS/etc/trafficserver/plugin.config"
"$TS/bin/traffic_server" > /tmp/traffic_server.out 2>&1 &
ts_pid=$!

code=000
for _ in $(seq 1 60); do
	if ! kill -0 "$ts_pid" 2>/dev/null; then
		echo "traffic_server exited early"; exit 1
	fi
	code="$(curl -s -o /tmp/astats.json -w '%{http_code}' http://127.0.0.1:8080/_astats || true)"
	[ "$code" = "200" ] && break
	sleep 2
done
echo "GET /_astats -> HTTP $code"
[ "$code" = "200" ] || { echo "astats did not answer"; exit 1; }
head -c 600 /tmp/astats.json; echo
grep -q '"ats"' /tmp/astats.json || { echo "unexpected astats output"; exit 1; }
echo "::endgroup::"

echo "OK: $(basename "$rpm_file") installs and runs on EL${el}"
