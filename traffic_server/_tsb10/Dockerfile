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
# Builder image for Apache Traffic Server 10.x RPMs on EL8 / EL9.
# ATS 10 builds with CMake and needs a C++20 compiler, so gcc-toolset-13
# (available on both EL8 and EL9) is used. OpenSSL comes from the OS
# (1.1.1 on EL8, 3.x on EL9), both supported by ATS 10.
ARG RHEL_VERSION=8
FROM rockylinux:${RHEL_VERSION}
ARG RHEL_VERSION=8
ENV RHEL_VERSION="$RHEL_VERSION"

RUN dnf install -y 'dnf-command(config-manager)' epel-release && \
	if [[ ${RHEL_VERSION%%.*} -ge 9 ]]; then \
		dnf config-manager --set-enabled crb; \
	else \
		dnf config-manager --set-enabled powertools; \
	fi && \
	dnf -y update ca-certificates && \
	dnf install -y \
		brotli-devel \
		cmake \
		expat-devel \
		flex \
		gcc-toolset-13-gcc \
		gcc-toolset-13-gcc-c++ \
		git \
		hwloc-devel \
		jansson-devel \
		libcap-devel \
		libcurl-devel \
		libmaxminddb-devel \
		libunwind-devel \
		libuuid-devel \
		luajit-devel \
		make \
		ncurses-devel \
		ninja-build \
		openssl-devel \
		pcre-devel \
		pcre2-devel \
		perl \
		pkgconfig \
		python3 \
		rpm-build \
		rsync \
		xz-devel \
		zlib-devel && \
	dnf clean all

RUN /usr/sbin/useradd -u 176 -r ats -s /sbin/nologin -d /

COPY build.sh /build.sh
COPY trafficserver.spec /rpmbuilddir/SPECS/trafficserver.spec

CMD set -o pipefail; /build.sh 2>&1 | tee /rpmbuilddir/RPMS/build-trafficserver.log
