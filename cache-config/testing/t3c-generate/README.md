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

# t3c-generate test fixture

Input for the **Test t3c on ATS** workflow (`.github/workflows/test_t3c_ats.yml`), which runs
`.github/scripts/test_t3c_ats.sh` on ATS 9 and ATS 10. It lets `t3c-generate` run with no Traffic Ops.

Everything here is plain JSON and **meant to be edited**. Nothing in the test script is hard-coded
to these values: change a file, and what is generated and checked changes with it. To use another
directory, set `T3C_FIXTURE_DIR`.

| File | What it is |
|---|---|
| `configdata.json` | The skeleton of the `t3cutil.ConfigData` which `t3c-request --get-data=config` would return: one EDGE server, its cache group, CDN, and the Parameters which aren't records (here, a `logging.yaml` location, so that file is generated and its version-dependent root node can be checked). It has a `package` / `trafficserver` Parameter, which the test sets to each ATS version it tries, or removes. |
| `records-params.json` | The `records.config` Parameters of the server's Profile, as an array of Traffic Ops Parameters. **This is the full set of a real edge Profile**: the `atsec` (edge) Profile of `infrastructure/ansible/roles/dataset_loader/defaults/main.yml`, with its two templated RAM cache values filled in, plus a few records which that dataset lacks but which ATS 10 renamed or removed, so every one of them is exercised. Add, remove or change records here. |
| `start-overrides.json` | Records (name without `CONFIG`/`LOCAL`, and the new `TYPE value`) which replace the ones in `records-params.json` **only when the test starts a real `traffic_server`**. A production Profile has ports 80 and 443, a multi-GB RAM cache and so on, which can't start in a container. `proxy.config.http.server_ports` must be set: the test checks ATS answers on that port, and not on 8080 (the default), which proves ATS parsed the generated file. |
| `ats10-expected.json` | An independent statement of what ATS 10 changed (from the ATS 10 upgrade notes and `tools/records/convert2yaml.py`): the records `renamed` and `removed`, and the records t3c `generated` itself from the server. The generated `records.yaml` is checked against it. |

`configdata.json` and `records-params.json` are merged by the test with
`jq '.server_parameters += $records'`, so records can be changed without touching the skeleton.

Two more files are for the files whose content depends on the ATS version: `hdr_rw_*.config`, `remap.config` and
`parent.config` (`.github/scripts/test_t3c_ats_files.sh`), which have nothing to depend on without delivery services:

| File | What it is |
|---|---|
| `delivery-services.json` | What the skeleton needs to have delivery services. Each array in it (`servers`, `cache_groups`, `topologies`, `delivery_services`, `delivery_service_servers`, `delivery_service_regexes`, `parent_config_parameters`) is **appended** to the skeleton's. It has two delivery services: `ds-live`, edge-only, with `maxOriginConnections` and the query string ignored in the cache key (for `hdr_rw_ds-live.config` and `remap.config`), and `ds-mso`, a multi-site-origin one in topology `t0` whose parents are two origin servers, with the `mso.parent_retry` Parameters (for `parent.config`). Note `ds-live` has no `topology` key on purpose: even an empty one makes t3c treat it as a topology delivery service. |
| `delivery-services-expected.json` | What each of those files must contain, and not contain, for each ATS major version (`min_ats` and `max_ats`, inclusive): for example `per_server.connection.max` from ATS 9 and `origin_max_connections` before, `cachekey.so` from ATS 7, and `parent_retry=` from ATS 6. The test checks each generated file against the rules for the version t3c should have generated for. |

## What is checked

For each ATS version the test tries, with the `package` Parameter set to a matching, a missing or
a different version, `t3c-generate` must produce only:

- `records.yaml` if the **installed** ATS is 10 or later, and
- `records.config` if it is 9 or earlier,

and when the installed version can't be found, the Parameter decides. For `records.config` every
Parameter must appear unchanged. For `records.yaml` every record must be at its new place under
`records:`, with the right type, renamed ones under their new names, and removed ones left out.
Then the generated file is deployed, and ATS is started on it.
