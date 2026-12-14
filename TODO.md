<!--
    Licensed to the Apache Software Foundation (ASF) under one
    or more contributor license agreements.  See the NOTICE file
    distributed with this work for additional information
    regarding copyright ownership.  The ASF licenses this file
    to you under the Apache License, Version 2.0 (the
    "License"); you may not use this file except in compliance
    with the License.  You may obtain a copy of the License at

      http://www.apache.org/licenses/LICENSE-2.0

    Unless required by applicable law or agreed to in writing,
    software distributed under the License is distributed on an
    "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
    KIND, either express or implied.  See the License for the
    specific language governing permissions and limitations
    under the License.
-->

# TODO

## ATS 10: t3c does not generate the default outbound `CONNECT` deny rule in `ip_allow.yaml`

- [ ] Decide whether t3c should generate ATS 10's outbound `CONNECT` deny rule, and add it if so.

**What ATS 10 does.** The default `ip_allow.yaml` of ATS 10 (checked in 10.2.1) ends with an outbound rule
which denies `CONNECT` tunnels to unspecified, loopback, private, link-local and IPv4-mapped IPv6 destinations:

```yaml
  - apply: out
    ip_addrs: [0.0.0.0/8, 127.0.0.0/8, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 169.254.0.0/16, ::1, fc00::/7, fe80::/10, ...]
    action: deny
    methods: CONNECT
```

ATS 9 has no such rule.

**The gap.** t3c replaces the whole `ip_allow.yaml` with the one it generates from Traffic Ops, and
`lib/go-atscfg/ipallowdotyaml.go` only emits `apply: in` entries. So a t3c-managed ATS 10 server does not have
this protection, unlike a stock ATS 10.

**To do**
- Have `MakeIPAllowDotYAML` emit the outbound deny rule when generating for ATS 10 and later (use the effective ATS version,
  `ATSMajorVersionWithInstalled`), so ATS 9 output does not change.
- Add a way to allow specific destination ranges, such as a Profile Parameter. ATS uses the first matching rule, so a
  more specific `apply: out` allow rule has to come before the deny.
- Add unit tests, and check in `.github/scripts/test_t3c_ats.sh` that ATS 10 still starts with it.

**If it is wanted on a server t3c does not manage:** delete the `apply: out` block from `ip_allow.yaml` to turn it
off, or add a more specific `apply: out` allow rule before it for the ranges that need `CONNECT`, then run
`traffic_ctl config reload`.
