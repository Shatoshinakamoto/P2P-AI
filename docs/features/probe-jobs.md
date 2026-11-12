# Toolchain probe jobs

Platform roadmap phase 4, part 2 ([platform-roadmap.md](../platform-roadmap.md) section 3, item 3). Go gateway only.
Status on 2026-11-08: built and tested (unit tests and the cloud Docker stack with the base and dev-core runners).
Since 2026-11-12 (Windows VM release, part 3b) a runner whose record says `windows` gets a Windows probe (section 2,
"Windows runners").

## 1. Overview

A sandbox runner tells the gateway which toolchains its image has. That is its capability record v1
([peer-capabilities.md](peer-capabilities.md)), written by `deploy/probe-platform.sh` when the runner starts. A run
can ask for toolchains with `requirements`, for example `{"languages": ["python>=3.12"], "tools": ["pytest"]}`
([sandbox-runner.md](sandbox-runner.md)).

Until now the gateway trusted the record as written. A probe job is a small run the gateway sends itself, with fixed
commands such as `python3 --version`, before any run with requirements goes to that runner. The gateway compares the
output with the record, and from then on it matches requirements only against what the probe confirmed.

The probe catches records that are stale or wrong. Examples are a toolchain that is not on the jobs' `PATH`, a version
that changed, a tool that was removed, or an operator's hand-written record that lists a language the image does not
have. It does not prove that a dishonest peer is honest (see section 6).

## 2. How it works

```mermaid
sequenceDiagram
  participant N as Go node
  participant G as Go gateway
  participant R as p2psandbox runner
  N->>G: capabilities with a sandbox record (platform v1)
  Note over G: peer routed (approved) and record new or changed: probe "pending"
  G->>N: signed run_job "probe-..." (origin admin, fixed steps)
  N->>R: envelope, unchanged
  R-->>N: evidence (stdout and stderr per step)
  N-->>G: command_result
  Note over G: re-validate (parseRunResult), compare, store the confirmed view: "passed", "partial" or "failed"
  G->>G: runs with requirements match the confirmed view only
```

1. **Trigger.** A node's capabilities message carries a `sandbox` record with a `platform` record. Once the peer is
   routed (approved, when `GATEWAY_NODE_REQUIRE_APPROVAL` is on), the gateway starts a probe if this record has not been
   probed yet. The same record again keeps the result. A changed record or a gone runner drops the old result at once.
2. **The probe job** is one `run_job` with `origin: "admin"`, `stop_on_failure: false`, `wall_s` 60 (or the runner's
   lower limit), 15 s per step, and no files, environment or collected paths. Its steps are fixed in
   `P2P-AI-Gateways/Go/internal/gateway/probe.go`:

   | Step | Command | Checks |
   |---|---|---|
   | 1 | `uname -s -m` | OS family and architecture (`Linux x86_64` is `linux`, `amd64`) |
   | 2 | `sh -c '<fixed script>' sh TOOL...` | Each claimed tool is a command on the jobs' `PATH` (`command -v`), or one of the fixed Python modules `numpy`, `pandas`, `pyarrow` that `python3 -E -P` finds with `importlib.util.find_spec` (not imported; the module name is passed as an argument, never as code) |
   | 3 and on | one per claimed toolchain, from the table below | The version matches the record exactly |

   | Toolchain in the record | Command |
   |---|---|
   | `python` | `python3 --version` |
   | `javascript` with runtime `node` | `node --version` |
   | `go` | `go version` |
   | `rust` | `rustc --version` |
   | `c` with runtime `gcc` | `gcc --version` |
   | `c++` with runtime `g++` | `g++ --version` |
   | `c` with runtime `clang` | `clang --version` |
   | `java` | `java -version` (only lines with `version "` are read) |

   These are the commands `deploy/probe-platform.sh` runs, and the version is read the same way: the first dotted
   number in the first five lines. An honest runner therefore always agrees with its own record. A command used by two
   toolchains runs once. Steps beyond the runner's step limit (at most 16) are left out, and those toolchains stay
   unconfirmed.

   **Windows runners** (a record with `os.family` `windows`, such as `p2psandbox.exe` in the Windows VM,
   [volunteer-windows-vm.md](volunteer-windows-vm.md)). Windows has no `uname` and no `sh`, so the plan differs:

   | Step | Command | Checks |
   |---|---|---|
   | 1 | `powershell.exe -NoLogo -NoProfile -NonInteractive -Command [Environment]::OSVersion.Platform;[Runtime.InteropServices.RuntimeInformation]::OSArchitecture` | Exactly two lines: `Win32NT`, then the .NET architecture (`X64` is `amd64`, `Arm64` is `arm64`, `X86` is `386`), matching the record's family `windows` and its `arch` |
   | (none) | no tools step | the claimed tools cannot be checked without `sh`; they stay unconfirmed |
   | 2 and on | one per claimed toolchain, as above, but `python --version` for `python` (Windows has no `python3` command) | The version matches the record exactly |

   Windows PowerShell is part of every Windows since 7 and is on the Windows runner's default job `PATH`. The one
   command argument has no space, so it reaches PowerShell unchanged. The runner's own record (`P2P_SANDBOX_PLATFORM=auto`)
   names no toolchains, so its probe is the OS step only and ends `passed` when the OS and the architecture match.
   The Go node module runs this exact command in a confined job on Windows (`internal/sandbox/sys_windows_test.go`,
   `TestGatewayProbeOSCommand`), so the gateway and the runner stay in step.
3. **Reading the answer.** The answer passes the same re-validation as any run (`parseRunResult` in `runs.go`: job id,
   allow-listed fields, size bounds). A step counts only if it started, did not time out and exited 0. The gateway reads
   only the version pattern and `have NAME` lines for names it asked about.
4. **Result.** The confirmed view is the record with only the confirmed toolchains and tools, and
   `"verification": "probed"`. The OS part is kept when family and architecture match. If they do not match, the OS
   part is cleared, so `os`, `distro` and `arch` requirements fail.

   | State | Meaning | Runs with requirements |
   |---|---|---|
   | `pending` | Queued, running, or waiting for the runner to be free | None (503 "still being probed") |
   | `passed` | Every toolchain, tool and the OS confirmed | Matched against the confirmed view |
   | `partial` | Some confirmed | Matched against the confirmed view (the confirmed part only) |
   | `failed` | Nothing confirmed (`mismatch`), or the probe could not run (`refused`, `invalid_result`, `timeout`, `offline`, `busy`, `queue_full`) | None |
   | `off` | `GATEWAY_RUN_PROBE=off` | Matched against the self-reported record |

   Runs **without** requirements are not affected by the probe state.
5. **Retries.** If the runner is busy, its queue is full, it goes offline or the probe times out, the gateway tries
   again every 2 s for up to 5 minutes, and then marks the probe `failed`. A `refused` or `invalid_result` answer is
   not retried. The node re-sends its capabilities when its runner comes back, and that starts a new probe. A probe
   that times out, whose peer goes offline, or that is no longer wanted is withdrawn from the peer's queue or
   cancelled on the runner (`cancel_run`, [sandbox-runner.md](sandbox-runner.md#cancel)), so a retry finds the runner
   free.
6. **Listing.** `GET /v1/peers/capabilities` adds a `sandbox` object to each peer. It is shown only to a key that may
   start runs: any key with `GATEWAY_EXEC=all`, and only the admin key with `GATEWAY_EXEC=admin`.

```json
{"name": "compose-node-a13037", "platform": {"...": "the node's own record"},
 "sandbox": {"runner_version": "0.1.0", "platform": {"...": "the runner's self-reported record"},
             "probe": {"state": "passed", "checked_at": "2026-11-08T13:30:35Z", "os_confirmed": true,
                       "unconfirmed_toolchains": [], "unconfirmed_tools": [],
                       "platform": {"capabilities_version": 1,
                                    "os": {"family": "linux", "distro": "debian", "version": "12", "arch": "amd64"},
                                    "toolchains": [{"language": "python", "version": "3.13.9", "tools": ["pip3", "pip"]}],
                                    "verification": "probed"}}}}
```

`sandbox` is `null` for a peer with no runner. In `probe`, `checked_at` and `reason` appear once the probe has
finished. `unconfirmed_toolchains` entries are `language/runtime@version`.

The gateway logs one line per finished probe:

```text
run probe: peer compose-node-a13037 passed; toolchains unconfirmed 0 of 4, tools unconfirmed 0, os confirmed true
```

Files:

| File | Purpose |
|---|---|
| `P2P-AI-Gateways/Go/internal/gateway/probe.go` | Probe plan, evaluation, retries, routing view, listing |
| `P2P-AI-Gateways/Go/internal/gateway/probe_test.go` | Plan, version reading, honest/stale/hostile answers, end to end, approval, access, size bound |
| `P2P-AI-Gateways/Go/internal/gateway/runs.go` | `startRun` matches requirements through `routingPlatform`; a run that names no OS never goes to a Windows runner |
| `P2P-AI-Gateways/Go/internal/gateway/windows_routing_test.go` | The Windows plan, honest and hostile PowerShell answers, the routing of runs with and without `os`, project copies kept off Windows runners (also a copy placed before the runner reported Windows) |
| `P2P-AI-Nodes/Go/internal/sandbox/sys_windows_test.go` (`TestGatewayProbeOSCommand`) | The Windows OS step in a real confined job (PC batch) |
| `P2P-AI-Gateways/Go/internal/gateway/node_attach.go` | Starts the probe once a peer is routed; keeps a run's slot over re-authentication |
| `deploy/smoke.py` (`check_probe`) | With `SMOKE_SANDBOX=1`: the listing shows `passed`, `os_confirmed` and `probed` |

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A record claims toolchains the runner's jobs cannot use | Runs with requirements match only the probe's confirmed view; `pending` and `failed` match nothing (deny by default) | CWE-345, NIST AC-3, ASVS V1.4 |
| Command injection through a record | The probe's commands are fixed in the gateway. Tool names are allow-listed (`[a-z0-9][a-z0-9+._-]{0,31}`) and passed as positional arguments (`"$t"`) to a fixed script, never as script text | CWE-78, CWE-88 |
| A hostile probe answer | Same re-validation as any run (job id bound, allow-listed fields, size bounds). Only a fixed version pattern and exact `have NAME` lines for asked names are read. Steps that failed, timed out or did not start count for nothing | CWE-20, CWE-345 |
| Memory exhaustion through probe answers | A probe's answer may use only `GATEWAY_MAX_BODY_BYTES`, not the larger run result bound; at most 8 probes run at once gateway-wide; retries stop after 5 minutes | CWE-400, CWE-770 |
| Work for an unapproved node | A peer is probed only once routed (approved), and a revoked peer's pending probe is dropped | NIST AC-3, CWE-284 |
| Probes as a way around the run policy | A probe runs inside the runner like any job (no network, read-only root, `cap_drop: ALL`, rlimits). It needs `GATEWAY_EXEC` on and a peer mode that serves `admin`, and the node applies its own policy to it | NIST AC-6, CM-7 |
| Leaking what runners exist | The `sandbox` object in the listing is shown only to keys that may start runs | NIST AC-6 |
| Log forging or data in logs | One log line per probe with the sanitized peer name, a fixed state and reason code, and counts. Never the output | CWE-117, CWE-532, NIST AU-2, AU-3 |
| Overclaiming the check | The level is `probed`, never `verified`: the output still comes from the peer | ASVS V1.4 |
| A Windows answer read as something else | The Windows OS step is read only for a `windows` record, and only two lines of `[A-Za-z0-9]` words count; a `uname`-style answer to a Windows record, or a Windows answer to a Linux record, confirms nothing. Tools on Windows are never confirmed (no `sh`) | CWE-20, CWE-345 |

These are engineering controls, not a compliance claim; formal compliance needs an assessment.

## 4. How to use it

Probing is on by default whenever runs are on (`GATEWAY_EXEC=admin` or `all`). Nothing needs to be set.

| Setting | Values | Default | Effect |
|---|---|---|---|
| `GATEWAY_RUN_PROBE` | `on`, `off` | `on` | `off` routes runs with requirements on the self-reported record again (less safe; for a runner whose image cannot run the probe commands, for example one without `sh` or `uname`) |

Check a runner's probe:

```sh
curl -sS -H "Authorization: Bearer $USER_KEY" http://127.0.0.1:8080/v1/peers/capabilities \
  | python3 -c 'import json,sys; [print(p["name"], (p.get("sandbox") or {}).get("probe")) for p in json.load(sys.stdin)["data"]]'
```

Integration stack (the smoke checks the probe with `SMOKE_SANDBOX=1`):

```sh
python deploy/generate_env.py
export NODE_LANG=go GATEWAY_EXEC=all P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock SMOKE_SANDBOX=1
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test run --rm smoke
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test down -v
```

Add `SANDBOX_TOOLKIT=dev-core-debian12 SMOKE_SANDBOX_DEV_CORE=1` for the dev-core image ([dev-images.md](dev-images.md)).

A client that sends a run with requirements right after a runner starts may get `503` "still being probed" for a few
seconds. Retry after `Retry-After`.

Runs follow the caller's trust level ([gateway-trust-levels.md](gateway-trust-levels.md) item 7). A runner below that level is
never described as "still being probed" to that caller, and once probed it gives `503 no_eligible_node`, as it would without
probing.

## 5. Dependencies

None added: Go standard library only. `go.mod` and `go.sum` are unchanged. A live `govulncheck` run was not possible in
the cloud container (vuln.go.dev is blocked there); run it on a machine with access (see Verify). Part 3b (2026-11-12)
adds no dependency either; govulncheck did run in the cloud that day: no vulnerabilities (section 8).

## 6. Limitations and known risks

- **A dishonest peer can fake the probe.** The output comes from the peer, so a peer that lies in its record can also
  lie in its probe answer. The probe catches stale and misconfigured records, not malicious ones. Signed toolchain
  manifests ([toolchain-manifests.md](toolchain-manifests.md)) add a check against the official images' contents, but the
  image digest in a record is a claim too. Evidence of real runs still shows what ran.
- **Distro and OS version are not probed.** They are kept as claimed when the OS family and architecture match.
- **Windows runners: tools are never confirmed** (there is no `sh` for the tools step), so a `tools` requirement
  matches no Windows runner while probing is on. The OS step needs Windows PowerShell with .NET Framework 4.7.1 or
  newer (every supported Windows 10 and 11 and Windows Server 2019 and newer); on an older system the step fails and
  the runner is never confirmed as Windows (fail closed).
- **Only the eight toolchains in the table can be confirmed.** Any other language in an operator's own record stays
  unconfirmed, so requirements for it match no runner while probing is on.
- **At most 60 tools** are checked per runner (the argv limit); more stay unconfirmed.
- **A probe holds the runner** for its duration (usually under a second): a run sent at that moment gets `503` busy.
- **The node's own platform record is not probed.** Chat requirements (`/v1/chat/completions` and the others) still
  match the node's self-reported record; only the sandbox runner can run a probe.
- **A failed probe stays failed** until the node re-sends its capabilities (when its runner restarts, or the node
  reconnects).

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| A run with requirements gets 503 "still being probed" | Wait a few seconds and retry; the probe of a new runner is in flight or waiting for the runner |
| `probe.state` is `failed` with reason `mismatch` | The runner's jobs do not see what its record says. Compare `unconfirmed_toolchains` with the image, and check the toolchain is on the runner's fixed `PATH` (`/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin`) |
| `probe.state` is `failed` with reason `refused` | The node or runner refused the job: check the node's `mode` (it must serve `admin`), and the runner's logs |
| `probe.state` is `failed` with reason `timeout`, `offline` or `busy` | The runner did not answer for 5 minutes. Check the runner is healthy; restarting it makes the node re-send its capabilities and starts a new probe |
| `probe.state` is `partial` and `os_confirmed` is false | `uname -s -m` in the runner does not match the record's OS family or architecture, so `os`, `distro` and `arch` requirements fail |
| A Windows runner's `probe.state` is `failed` with reason `mismatch` | Its PowerShell step did not print `Win32NT` and the record's architecture: compare the record's `arch` with the machine (an Arm64 PC with an amd64 runner build may report `Arm64`), and check that `powershell.exe` is on the runner's job `PATH` (`P2P_SANDBOX_PATH`) |
| The listing has no `sandbox` field | The key may not start runs (`GATEWAY_EXEC=off`, or `admin` with a user key) |
| `probe.state` is `off` | `GATEWAY_RUN_PROBE=off` is set |

## 8. Test evidence

The probe itself (2026-11-08) was tested before the `HistoryTest/` archive began (2026-11-11); its evidence is in its pull
request. Runs since then:

- Windows runners (part 3b of the Windows VM release, 2026-11-12), cloud, on the tree merged with main:
  [HistoryTest/runs/2026-11-12_193051Z_gateway-windows-routing_fdf9124](../../HistoryTest/runs/2026-11-12_193051Z_gateway-windows-routing_fdf9124/RUN.md), **pass**: the whole gateway module with `-race`, vet for
  linux, windows and darwin, govulncheck, seven mutations (each removed rule makes its test fail), the probe's
  PowerShell argv equals the one `TestGatewayProbeOSCommand` runs, and the node module builds that Windows test.
  Earlier: [2026-11-12_192120Z_gateway-windows-routing_cfa31a1](../../HistoryTest/runs/2026-11-12_192120Z_gateway-windows-routing_cfa31a1/RUN.md)
  (**fail**, a harness fault, see its notes) and
  [2026-11-12_192601Z_gateway-windows-routing_cfa31a1](../../HistoryTest/runs/2026-11-12_192601Z_gateway-windows-routing_cfa31a1/RUN.md)
  (**pass**, before the late-copy rule).
- PC (rd38, Windows 11, medium integrity): `TestGatewayProbeOSCommand`
  [2026-11-12_194703Z_sandbox-windows_0b399ca](../../HistoryTest/runs/2026-11-12_194703Z_sandbox-windows_0b399ca/RUN.md), **pass**:
  the gateway's PowerShell step answers `Win32NT` and `X64` in a confined job.
- Not yet shown: the probe against the real runner in the VM.
