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

# t3c mapper test fixture

Input of the **Mapper** workflow (`.github/workflows/test_t3c_mapper.yml`), which runs
`.github/scripts/test_t3c_mapper.sh`. It checks the `remap.config` and `parent.config` which `t3c-generate` makes from
mapper rules, when an Edge cache group's parent is a Mid cache group (Edge -> Mid -> destination).

## The CDN

| What | Name |
|---|---|
| CDN | `mapper-cdn`, domain `mapper.t3c.invalid` |
| Cache groups | `ATS-EDGE` (`EDGE_LOC`), whose primary parent is `ATS-MID` (`MID_LOC`) |
| Edges (Profile `ATS_EDGE`) | `ats-edge-1`, `ats-edge-2`, domain `cdn.t3c.invalid`, both assigned to the delivery service |
| Mids (Profile `ATS_MID`) | `ats-mid-1`, `ats-mid-2`, domain `cdn.t3c.invalid` |
| Delivery service | `ds-media`, `HTTP`, no topology, origin `http://ds-origin.t3c.invalid`, with an Edge header rewrite and `maxmind_acl.so` as remap text |
| Mapper | `mapper_mode` `prepend`, and the rules in `mapper_rules.config` |

## Files

| File | What it is |
|---|---|
| `configdata.json` | The `t3cutil.ConfigData` which `t3c-request --get-data=config` would return, without `server`. The test sets `server` to each cache in turn. Both Profiles have the `package` / `trafficserver` (`10.2.1`), `vgl_mapper.config` / `mapper_mode` and `mapper_rules.config` / `mapper_map` Parameters. |
| `mapper_rules.config` | The value of the `mapper_map` Parameter, one rule per line, as it is in Traffic Ops. The test puts it in `configdata.json`. Here: eleven `map` rules. The `media-*` and `proxy-*` ones have `BackupIsProxy` true, so they go Edge -> Mid -> the destination, or its backup; the `nproxy-*` ones have it false, so the Edge goes straight to the destination and its backups, and the Mids have no lines for them. The `*-wa-*` ones have ad insertion: the Edge sends playlists (`.m3u8`) to the ad inserter, or the destination. |
| `expected/<host>/<file>` | What `t3c-generate` must make for that cache: exactly that text, apart from the first line (the `DO NOT EDIT - Generated for ...` comment) and trailing blank lines. Each directory is a cache which is tested, and each file in it a file which is checked. |

To change what is tested, edit `mapper_rules.config` and the expected files. To test another cache, add it to
`servers` in `configdata.json` and add its directory under `expected/`.

## Running it locally

```sh
cd cache-config/t3c-generate && go build -o /tmp/t3c-generate . && cd -
bash .github/scripts/test_t3c_mapper.sh /tmp/t3c-generate
```

The installed ATS, if any, is hidden from `t3c-generate`, so the result doesn't depend on the host. On a difference,
the script prints a `diff -u` of the expected and the generated file.
