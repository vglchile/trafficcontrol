#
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
# Apache Traffic Server 10.x (CMake build). Version/Epoch/Release follow the
# same scheme as traffic_server/_tsb/trafficserver.spec (ATS 9.x).

%global src %{_topdir}/SOURCES/src
%global git_args --git-dir="%{src}/.git" --work-tree="%{src}"
%global tag %(git %{git_args} describe --long |      sed 's/^\\\(.*\\\)-\\\([0-9]\\\+\\\)-g\\\([0-9a-f]\\\+\\\)$/\\\1/' | sed 's/-/_/')
%global distance %(git %{git_args} describe --long | sed 's/^\\\(.*\\\)-\\\([0-9]\\\+\\\)-g\\\([0-9a-f]\\\+\\\)$/\\\2/')
%global commit %(git %{git_args} describe --long |   sed 's/^\\\(.*\\\)-\\\([0-9]\\\+\\\)-g\\\([0-9a-f]\\\+\\\)$/\\\3/')
%global git_serial %(git %{git_args} rev-list HEAD | wc -l)
%{!?tc_commit: %global tc_commit %{commit}}
%global install_prefix /opt
%global ts_prefix %{install_prefix}/%{name}
%global ts_etc %{ts_prefix}/etc/trafficserver
%global _find_debuginfo_dwz_opts %{nil}
%global debug_package %{nil}

Name:		trafficserver
Version:	%{tag}
Epoch:		%{git_serial}
Release:	%{distance}.%{tc_commit}%{?dist}
Summary:	Apache Traffic Server
Vendor:		Apache
Group:		Applications/Communications
License:	Apache License, Version 2.0
URL:		https://github.com/apache/trafficserver
Requires:	hwloc, pcre2, libcap
BuildRequires:	cmake >= 3.20, gcc-toolset-13-gcc-c++, openssl-devel, pcre2-devel, hwloc-devel, libcap-devel, zlib-devel
Source: src

%description
Apache Traffic Server with Apache Traffic Control modifications and environment specific modifications

%prep
%setup -c -T
cp -far %{src}/. .

%build
cmake -S . -B build -G Ninja \
	-DCMAKE_BUILD_TYPE=Release \
	-DCMAKE_INSTALL_PREFIX=%{ts_prefix} \
	-DWITH_USER=ats \
	-DWITH_GROUP=ats \
	-DBUILD_NUMBER=%{release} \
	-DBUILD_EXPERIMENTAL_PLUGINS=ON \
	-DENABLE_AUTEST=OFF \
	-DENABLE_DOCS=OFF \
	-DBUILD_TESTING=ON
cmake --build build %{?_smp_mflags}
# The plugin verify tests run traffic_server, which needs its install prefix
# (/opt/trafficserver) to exist. The build runs as root in a throwaway container,
# so install there for the tests; the RPM itself is still built from the staged install below.
cmake --install build
ctest --test-dir build --output-on-failure %{?_smp_mflags}

%install
DESTDIR=$RPM_BUILD_ROOT cmake --install build

mkdir -p $RPM_BUILD_ROOT%{ts_etc}/snapshots
mkdir -p $RPM_BUILD_ROOT/usr/lib/systemd/system
cp build/rc/trafficserver.service $RPM_BUILD_ROOT/usr/lib/systemd/system/

# The set of default config files and top-level install directories varies
# between 10.x minors, so build the file list from what was installed:
#  - every top-level dir except etc/ and var/ (bin, include, lib, libexec, share...)
#  - every file directly in etc/trafficserver as a noreplace config owned by ats
#  - every sub-directory of etc/trafficserver (body_factory, ...) as-is
( cd $RPM_BUILD_ROOT
  find .%{ts_prefix} -mindepth 1 -maxdepth 1 -type d ! -name etc ! -name var | sed 's#^\.##'
  find .%{ts_etc} -mindepth 1 -maxdepth 1 -type f | sed 's#^\.#%config(noreplace) %attr(644,ats,ats) #'
  find .%{ts_etc} -mindepth 1 -maxdepth 1 -type d ! -name snapshots | sed 's#^\.##'
) > %{_builddir}/trafficserver-files.list

%clean
rm -rf $RPM_BUILD_ROOT

%pre
id ats &>/dev/null || /usr/sbin/useradd -u 176 -r ats -s /sbin/nologin -d /

%post
/bin/systemctl daemon-reload
/bin/systemctl enable trafficserver

%preun
/bin/systemctl stop trafficserver

# if 0 uninstall, if 1 upgrade
if [ "$1" = "0" ]; then
	/bin/systemctl disable trafficserver
fi

%postun
# Helpful in understanding order of operations in relation to install/uninstall/upgrade:
#     https://fedoraproject.org/wiki/Packaging:Scriptlets

# Always do this because the service file may have been updated.
/bin/systemctl daemon-reload

# if 0 uninstall, if 1 upgrade
if [ "$1" = "0" ]; then
	id ats &>/dev/null && /usr/sbin/userdel ats
fi

%files -f %{_builddir}/trafficserver-files.list
%license LICENSE
%defattr(-,root,root)
%attr(644,-,-) /usr/lib/systemd/system/trafficserver.service
%dir %{ts_prefix}
%dir %{ts_prefix}/var
%attr(-,ats,ats) %{ts_prefix}/var/trafficserver
%dir %{ts_prefix}/var/log
%attr(-,ats,ats) %{ts_prefix}/var/log/trafficserver
%dir %{ts_prefix}/etc
%attr(-,ats,ats) %dir %{ts_etc}
%attr(-,ats,ats) %dir %{ts_etc}/snapshots

%changelog
* Sun Dec 13 2026 C Guajardo <cguajardo(at)vgl.cl>
- ATS 10.x CMake build for EL8/EL9, based on the ATS 9.x spec
