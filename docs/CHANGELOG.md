## 2026-11-08 - Sandbox workspace tools: commands, tests and git on a project's node copy (platform roadmap phase 5)

### Added
- Go gateway: the `exec-sandbox` tools `run_command` (`argv` list, no shell) and `run_tests` (`pytest`, `unittest`, `go`, `npm`, `cargo`, `make`), and the read-only `git` tools `git_status`, `git_diff` and `git_log`, behind the workspace tool routes (`POST /v1/projects/{id}/workspace/tools/{tool}`). They have `access: exec`: the editor role and `GATEWAY_EXEC` for the key (`403 exec_not_allowed` otherwise). The gateway signs a `run_job` with one fixed step and `workspace: {workspace_id, max_files, max_bytes}` for the node that holds the project's ready copy, and answers with the step's evidence and the snapshot's record (`files`, `bytes`, `manifest_sha256`, `matches_copy_version`), marked `untrusted` and `self_reported`. Unknown arguments, a string `argv`, a `path` outside `cwd` and non-ASCII paths are 400; git runs with hooks, fsmonitor, external diff, textconv, pager and system/global config off.
- Go node: `run_job.workspace` sends a snapshot of the named copy to the runner as `workspace_files` (read under the copy's workspace lock, links and special files refused, each file re-opened and re-hashed, signed bounds and the runner's name rule checked first). Advertises `sandbox.node_features: [..., "workspace_v1"]`.
- p2psandbox 0.3.0: `workspace_files` for a signed `workspace` (count and bytes within the signed bounds and `P2P_SANDBOX_MAX_WORKSPACE_FILES` / `P2P_SANDBOX_MAX_WORKSPACE_BYTES`, defaults 4096 and 32 MiB, `0` = off; canonical paths; no repeats or file/folder collisions with `files` and `inputs`), `evidence.workspace`, `features: ["inputs_v1", "workspace_v1"]`, limits `max_workspace_files` and `max_workspace_bytes` in `GET /v1/sandbox/info`.
- `deploy/compose.yml`: `GATEWAY_WORKSPACE_SYNC` and `GATEWAY_WORKSPACE_TOOLS` passed to the gateway (default off), `SMOKE_WORKSPACE_TOOLS` to the smoke; `deploy/smoke.py` checks the sandbox workspace tools on a copied project (8 checks; 43/43 with the sandbox profile in Docker).
- Tests: gateway `node_workspace_sandbox_test.go` (end to end, hostile arguments, deny by default, peer answers, cancel when the client leaves, real `git` with planted fsmonitor/pager/external diff), node `sandbox_workspace_test.go`, runner `TestWorkspaceSnapshot` and `TestServerWorkspaceSnapshot`.

### Changed
- Go gateway: the workspace tool list shows `access: exec` for sandbox tools and `allowed` takes `GATEWAY_EXEC` into account; the sandbox kind now has a runner (a kind without one still answers 501). The F2 tests were fitted to the registered kind.
- Docs: new [features/sandbox-workspace-tools.md](features/sandbox-workspace-tools.md); updated [features/node-workspace-tools.md](features/node-workspace-tools.md), [features/sandbox-runner.md](features/sandbox-runner.md), [features/files-workspaces-agents-mcp-design.md](features/files-workspaces-agents-mcp-design.md), [commands/p2psandbox.md](commands/p2psandbox.md), `P2P-AI-Nodes/spec/NODE-SPEC.md` (sections 3 and 3.2), `P2P-AI-Gateways/SPEC.md`, [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md), docs index.

## 2026-11-08 - Run inputs by reference (platform roadmap phase 3 follow-up)

### Added
- `POST /v1/runs` accepts `inputs: [{name, file_id}]`: files the calling key already stored (uploads, earlier run archives) are used by the job without being sent again. The Go gateway resolves each id among the key's own records (404 for another key's or an unknown id, 409 for a quarantined, rejected or unscanned record), signs their size and SHA-256 from its records into `run_job.inputs` with a grant token `input_grant` for exactly those files and the chosen peer (`grantFiles`, revoked when the run ends), and lists them in the answer (`inputs: [{name, file_id, sha256, bytes}]`).
- Go node: downloads the inputs with the grant from the node listener's `GET /v1/node/files/{file_id}` (the workspace-sync download: size cap, SHA-256 check, retries), into a private temporary folder removed after the job, and sends them to the runner as `input_data` next to the unchanged envelope. It advertises `sandbox.node_features: ["inputs_v1"]`; failures are `invalid_argument` (bad list, before any download), `aborted` (an input changed or the grant was refused; the gateway answers 409) or `unavailable`.
- p2psandbox 0.2.0: `POST /v1/sandbox/run` takes `input_data` and checks each entry against the signed `inputs` (count, order, exact size, SHA-256) before writing them with the inline `files` (one count, byte budget and path namespace; paths must be canonical). `GET /v1/sandbox/info` lists `features: ["inputs_v1"]`.
- Gateway peer choice: a run with inputs goes only to a peer whose node and runner both list `inputs_v1` and whose runner's `max_files` and `max_files_bytes` cover it (`503 no sandbox peer accepts these inputs by reference`).
- `deploy/smoke.py` (with `SMOKE_SANDBOX=1`): uploads a file, runs `sha256sum` on it as an input, and checks that another key cannot use it (404).

### Changed
- Docs: [features/sandbox-runner.md](features/sandbox-runner.md) (new "Inputs by reference" section, request field, threats, limitations, troubleshooting), [commands/p2psandbox.md](commands/p2psandbox.md) (API), `P2P-AI-Nodes/spec/NODE-SPEC.md` (sections 3 and 3.2), `P2P-AI-Gateways/SPEC.md` (`POST /v1/runs`), [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md).

### Verification
- Gateway: `go vet ./...` and `go test -race ./...` pass. New `TestParseRunRequestInputs` (11 hostile input lists, a name reused from `files`, client size and digest never accepted), `TestRunsInputsByReference` (peers without the feature or budget are not chosen, the node downloads the input with the signed grant and not without it, signed refs come from the record, the grant is revoked after the run, another key's record is 404 without echoing the id, quarantined is 409, a node's `aborted` is 409 without peer text), `TestParseSandboxCaps` (feature on both sides, limits clamped). Four mutations of the new code (no revoke, no budget check, no quarantine check, `||` for `&&` on the features) each fail the tests.
- Node: `TestRunJobInputsAreDownloadedAndSupplied` (content in order, an empty file, unchanged envelope, nothing left in the temporary folder, no `input_data` without inputs), `TestRunJobInputsRefusedBeforeTheRunner` (9 cases: bad or missing grant, bad digest, id, size, too large, too many, content changed, grant refused; the runner never called; the node not left busy).
- Runner: `TestInputsByReference` (9 withheld or changed contents refused, 15 hostile lists, shared count; a real job reads the inputs and an inline file), `TestServerSuppliesInputs` (forged, missing, and unexpected content are 400).
- Cloud Linux container, Docker 29.9.2: `deploy/compose.yml --profile sandbox --profile test` with the Go node, `GATEWAY_EXEC=all`, `SMOKE_SANDBOX=1`: 35/35 (the two new inputs checks included); `compose-hardening-check.py --running` 28/28.

## 2026-11-08 - Sandbox runner for peer nodes (platform roadmap phase 3 follow-up)

### Added
- `deploy/peer-node/compose.yml`: optional `sandbox` service (profile `sandbox`) with the same container settings as `deploy/compose.yml` (no network, UID 10002, read-only root, no capabilities, `no-new-privileges`, `pids_limit`, memory and CPU limits, tmpfs workspaces, the runner as PID 1). It mounts only the gateway's public key and the socket volume. New `.env` keys `COMPOSE_PROFILES`, `P2P_NODE_SANDBOX_SOCKET`, `SANDBOX_TOOLKIT`, `P2P_SANDBOX_IMAGE`, `P2P_SANDBOX_MEM_GB`, `P2P_SANDBOX_CPUS`, `P2P_SANDBOX_MAX_WALL_S` (in `.env.example`, commented out). Off unless the profile and the socket are both set.
- `deploy/gateway/compose.yml` passes `GATEWAY_EXEC` (default `off`) and `GATEWAY_RUN_PROBE` (default `on`), so a public gateway can offer runs ([configuration/gateway-compose.md](configuration/gateway-compose.md)).
- `scripts/peer-node-tls-test.sh --sandbox`: the peer node also runs the sandbox runner, and the smoke runs its sandbox checks over https ([commands/peer-node-tls-test.md](commands/peer-node-tls-test.md)).
- `setup.sh --sandbox base|dev-core-debian12|dev-core-ubi9` and `--sandbox-image REF` (`setup.ps1 -Sandbox`, `-SandboxImage`): write those keys, refuse any other value or a non-Go node (exit 2), and check after start that the runner is running.

### Changed
- Docs: [configuration/peer-node-compose.md](configuration/peer-node-compose.md) (overview, threats, keys, fixed settings, troubleshooting), [commands/peer-node-setup.md](commands/peer-node-setup.md) (options, security, example, verification), [features/sandbox-runner.md](features/sandbox-runner.md) ("Give a peer a sandbox", limitations), [platform-roadmap.md](platform-roadmap.md) phase 3, [MASTER-TODO.md](MASTER-TODO.md) section 11.

### Verification
- `docker compose config -q` for `deploy/peer-node/compose.yml` with and without the `sandbox` profile; `scripts/compose-hardening-check.py -f deploy/peer-node/compose.yml --profile sandbox --placeholders`: 42 passed, 0 failed (14 for `sandbox`).
- `scripts/peer-node-tls-test.sh --no-build --sandbox` (new option) in the cloud Linux container: the public TLS gateway (`deploy/gateway/compose.yml`, now passing `GATEWAY_EXEC` and `GATEWAY_RUN_PROBE`) and a peer node set up by `setup.sh --sandbox base`: **ALL PASS**, 16 checks (the runner is running and has only loopback) plus smoke 38/38 over https with approval on (a job through gateway → node → runner, no network, read-only root, sandbox user, step timeout, no leftover process, refused shell string, cancel after the client leaves, toolchain probe). The sandbox service alone also started healthy as UID 10002 with only `lo`, and `compose-hardening-check.py --running` passed 7/7 on it.
- `setup.sh --no-start --no-gateway-check -y` in a scratch copy: `--sandbox dev-core-debian12` writes the four keys and Compose then lists `sandbox`; without it they stay commented out; `--sandbox evil` and `--sandbox base --lang rust` exit 2. `setup.ps1` was not run (no PowerShell in the cloud container).

## 2026-11-08 - Cancel sandbox runs the gateway no longer waits for (platform roadmap phase 3 follow-up)

### Added
- NODE-SPEC command `cancel_run{job_id}`. The Go gateway sends it, signed, when it stops waiting for a run: the client closed the request (499), the wait timed out (504) or the peer went offline (502); also when a probe job times out or is dropped. When the `run_job` is still in the peer's queue it is withdrawn instead and never delivered.
- Go node: forwards `cancel_run` unchanged to the runner in every mode (`sandbox_client.go`); without a sandbox socket it answers `permission_denied` / `sandbox_disabled`. The answer is `{cancelled: bool}`; runner refusals keep a known code and a fixed message.
- p2psandbox: `POST /v1/sandbox/cancel` (body at most 64 KiB). It verifies the gateway's envelope like `/run` (signature, replay cache), accepts only `cancel_run` and stops the job with that id: every step's process group is killed, the remaining steps are skipped and the evidence says `cancelled`. A cancel for a job that is not running is remembered for 2 minutes (at most 64 ids), so a `run_job` that arrives after its cancel does not run.

### Changed
- Evidence and the `POST /v1/runs` answer can have `status: "cancelled"` (only after a gateway cancel).
- Docs: [features/sandbox-runner.md](features/sandbox-runner.md) (new "Cancel" section, threat table, the "No cancel" limitation replaced), [features/probe-jobs.md](features/probe-jobs.md) (retries), [commands/p2psandbox.md](commands/p2psandbox.md), `P2P-AI-Nodes/spec/NODE-SPEC.md` section 3.2, `P2P-AI-Gateways/SPEC.md`.

### Verification
- Runner: `go test -race ./internal/sandbox/` with new `TestServerCancel` (a signed cancel stops a `sleep 30` job within seconds with status `cancelled` and skips the next step; a cancel for another id, a foreign key, a `run_job` sent to `/cancel`, a bad id and a replayed cancel are refused or do nothing; a cancel that overtakes its job stops it before any step; the next job runs normally) and `TestEarlyCancelBounds`.
- Node: `go test -race ./...` with `TestCancelRunForwardsSignedEnvelope` (unchanged envelope, works in `DISABLED` mode), `TestCancelRunRefusedWithoutSandbox` and `TestCancelRunRunnerRefusalFailsClosed` (no runner text in the result).
- Gateway: `go test -race ./...` with `TestRunsCancelAbandonedJob` (the client leaves after 1 s: one `cancel_run` naming exactly that job id, the run slot is freed; a queued `run_job` is withdrawn and never reaches the node).

## 2026-11-08 - Toolchain probe jobs for sandbox runners (platform roadmap phase 4, part 2)

### Added
- Go gateway `probe.go`: when a routed peer's sandbox record (with a capability record v1) is new or changed, the gateway sends the runner one `run_job` of fixed commands: `uname -s -m`, a `command -v` check for each claimed tool, and the version command of each claimed toolchain (`python3 --version`, `node --version`, `go version`, `rustc --version`, `gcc`/`g++`/`clang --version`, `java -version`). It compares the output with the record and keeps the confirmed view (`"verification": "probed"`). States: `pending`, `passed`, `partial`, `failed` (with a reason code), `off` ([features/probe-jobs.md](features/probe-jobs.md)).
- `POST /v1/runs`: with probing on, `requirements` match only the confirmed view. A runner not probed yet, or whose probe failed, matches no requirements; a pending probe gives `503` "still being probed". Runs without requirements are not affected.
- `GATEWAY_RUN_PROBE` (`on` default, `off`), in `deploy/compose.yml` and `P2P-AI-Gateways/.env.example`.
- `GET /v1/peers/capabilities`: a `sandbox` object per peer (runner version, its record and the probe state with the confirmed view), shown only to keys that may start runs.
- `deploy/smoke.py` (`check_probe`, with `SMOKE_SANDBOX=1`): the listing shows the probe `passed`, `os_confirmed` and labelled `probed`.
- Admin GUI config wizard: `GATEWAY_RUN_PROBE` (`on`, `off`).

### Fixed
- Go gateway: a node that re-authenticates while a run is in flight keeps that run's slot, so a second job is not sent to a runner that is still busy, and the run's result still gets the run result bound.

### Changed
- Docs: [features/sandbox-runner.md](features/sandbox-runner.md) (peer choice, errors, troubleshooting), [features/peer-capabilities.md](features/peer-capabilities.md), [features/dev-images.md](features/dev-images.md), [configuration/deploy-compose.md](configuration/deploy-compose.md), `P2P-AI-Gateways/SPEC.md`, [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md), [README.md](README.md).

### Verification
- Go gateway: `go vet ./...` and `go test -race ./...` pass. New `probe_test.go`: the fixed plan and its step limit, version reading (including the five-line and `version "` rules), honest, stale (upgraded node, removed pytest, other architecture) and hostile answers (shell text, unasked tools, failed, timed-out and unstarted steps, a short answer), end to end over the attachment protocol (pending, passed, partial, refused, foreign evidence, busy then retried, runner gone), no probe before approval, listing access by exec mode, the result size bound during a probe, and `GATEWAY_RUN_PROBE=off`.
- Docker in the cloud Linux container (2026-11-08, Docker 29.9.2, images built offline from the repository's Dockerfiles as for phase 3): `deploy/compose.yml` with the Go node and `--profile sandbox`: base runner 25/25 (probe passed, 1 toolchain), dev-core Debian 12 stand-in 31/31 (probe passed, all 4 toolchains and their tools confirmed).

## 2026-11-08 - dev-core sandbox images for Debian 12 and UBI 9 (platform roadmap phase 4, part 1)

### Added
- `deploy/Dockerfile.sandbox.dev-core-debian12` and `deploy/Dockerfile.sandbox.dev-core-ubi9`: the sandbox runner with git, gcc/g++/make, Python (3.13 on Debian, 3.12 on UBI) with pip and pytest, and Node.js 22 with npm, so jobs can build and test code with no network. Base images pinned by digest; Debian and UBI packages from their signed archives; Node.js is the binary from the pinned official image. Each image reports its toolchains and tag in its capability record, and the gateway routes runs by them. Documented in [features/dev-images.md](features/dev-images.md).
- `deploy/requirements/sandbox-dev-core.in` and `.txt`: pytest 9.2.0 and its four dependencies, exact versions with SHA-256 hashes ([files/deploy-requirements.md](files/deploy-requirements.md)).
- `deploy/compose.yml`: `SANDBOX_TOOLKIT` picks the runner image for the `sandbox` service (empty: base; `dev-core-debian12`; `dev-core-ubi9`).
- `deploy/smoke.py`: `SMOKE_SANDBOX_DEV_CORE=1` builds C and C++ through make and runs them, runs Node.js, pytest and git in one job, and checks that a run needing a toolchain no runner has gets 503.
- `scripts/release.py`: `sandbox`, `sandbox-dev-core-debian12` and `sandbox-dev-core-ubi9` are release images, so each gets SPDX and CycloneDX SBOMs, the trivy gate and a cosign signature ([commands/release.md](commands/release.md)).

### Changed
- CI `pip-audit` also checks `deploy/requirements/sandbox-dev-core.txt`.
- `deploy/smoke.py`: `step()` returns an empty step instead of failing when a run has fewer steps.
- Docs: [configuration/deploy-compose.md](configuration/deploy-compose.md), [features/sandbox-runner.md](features/sandbox-runner.md), [platform-roadmap.md](platform-roadmap.md) phase 4, [MASTER-TODO.md](MASTER-TODO.md) section 11 and the docs index.

### Verification
- `pip-audit --require-hashes` on the new lock: no known vulnerabilities (2026-11-08). `pip download --require-hashes` resolves it for Python 3.12 and 3.13. `scripts/test_release.py`: 9 passed.
- Docker in the cloud Linux container (2026-11-08): `deb.debian.org` and Red Hat's registry and RPM repositories are blocked there. Debian: the stack ran with a stand-in for the apt step (`python:3.13-bookworm`, the same Debian 12 and Python 3.13 with git and build-essential already installed) and the rest of the Dockerfile unchanged. `deploy/compose.yml` with `--profile sandbox --profile test`, `NODE_LANG=go`, `SANDBOX_TOOLKIT=dev-core-debian12`, `SMOKE_SANDBOX=1`, `SMOKE_SANDBOX_DEV_CORE=1`: smoke 30/30; `compose-hardening-check.py --running` passes. The runner's record lists Python 3.13.18 (pip, pytest), Node.js 22.23.4 (npm, npx), gcc and g++ 12.2.0 (make), Debian 12. UBI: everything but the RPM, Python and pip steps was built and started (`--check`: no network, RHEL 9.8, Node.js 22.23.4, tag `dev-core-ubi9`).
- Docker on the maintainer's PC: pending (both Dockerfiles unmodified, with the same smoke).

## 2026-11-08 - Sandbox runner and `POST /v1/runs` (platform roadmap phase 3)

### Added
- `p2psandbox` (`P2P-AI-Nodes/Go/cmd/p2psandbox`, package `internal/sandbox`, Linux only): a runner that serves gateway-signed `run_job` commands on a Unix socket, one job at a time. It verifies each envelope itself (gateway id, TTL, clock skew, Ed25519 signature, its own replay cache), writes the job's files into a fresh workspace, runs each step as an `argv` array with no shell and a clean environment, and returns evidence for every step (argv, exit code, signal, duration, stdout and stderr with caps, `timed_out`) plus an optional ZIP of collected files with its SHA-256. It refuses to start as root, when it is not PID 1, or when its namespace has a network interface other than `lo`. After each job it kills every leftover process and checks that its socket was not replaced (exit 3 if it was). Documented in [commands/p2psandbox.md](commands/p2psandbox.md).
- `deploy/Dockerfile.sandbox` and a `sandbox` service (profile `sandbox`) in `deploy/compose.yml`: `network_mode: none`, read-only root, `cap_drop: ALL`, `no-new-privileges`, UID 10002 (not the node's 10001), `pids_limit`, memory and CPU limits, size-bounded tmpfs workspace. The socket directory is a tmpfs volume the node mounts read-only. Documented in [configuration/deploy-compose.md](configuration/deploy-compose.md) (new page for the whole file).
- Go node: `sandbox_socket` (`P2P_NODE_SANDBOX_SOCKET` in the entrypoint). With it set, the node applies its own origin policy to `run_job`, forwards the signed envelope unchanged to the runner, relays the evidence, and adds a `sandbox` record (runner version, `network`, limits, platform) to its capabilities. It re-checks the runner every 30 s and re-sends its capabilities when the runner comes or goes. Without it, `run_job` is refused. The other four node languages refuse `run_job`, and the entrypoint refuses the setting for them.
- Go gateway: `POST /v1/runs` (`GATEWAY_EXEC=off|admin|all`, default `off`, which answers 404). It validates the request against a strict schema (files, steps, env, collect, wall_s, stop_on_failure, requirements), picks an idle attached peer whose sandbox record says `network: "none"`, whose limits fit and whose `mode` serves the caller's origin, sends a signed `run_job`, re-validates the answer field by field, and stores the archive in the artifact registry under the caller's key (download at `/v1/artifacts/{id}/download`). New settings `GATEWAY_RUN_MAX_REQUEST_BYTES`, `GATEWAY_RUN_MAX_RESULT_BYTES`, `GATEWAY_RUN_MAX_CONCURRENT`; metrics class `runs`. Documented in [features/sandbox-runner.md](features/sandbox-runner.md) and `P2P-AI-Gateways/SPEC.md`.
- Run archives list every file as `{path, bytes, sha256}` (the file-reference shape workspace sync uses, so outputs can go into a workspace commit). The gateway opens the archive and checks every member against the list (no missing, extra, duplicate, non-regular or `..` members; sizes and digests must match; decompression bounded to 64 MiB).
- `deploy/smoke.py`: with `SMOKE_SANDBOX=1`, runs a job with a file and an archive, downloads the archive from the registry (or takes it inline when the registry refused it) and checks its contents, SHA-256 and file list, that the job has no network, cannot write the root filesystem and runs as `10002:10001`, that a timed-out step is killed and leaves no process behind, that a program the job writes can run from its workspace (the `/work` tmpfs is mounted with an explicit `exec`, since Docker's tmpfs default is `noexec`), and that a shell string is refused (400).

### Changed
- Admin GUI config wizard (`admin_ui.go` schema): lists `GATEWAY_EXEC`, `GATEWAY_RUN_MAX_REQUEST_BYTES`, `GATEWAY_RUN_MAX_RESULT_BYTES` and `GATEWAY_RUN_MAX_CONCURRENT` with their ranges.
- `P2P-AI-Nodes/spec/NODE-SPEC.md`: `run_job` in the command set (section 3.2), the `sandbox` capabilities record, and `sandbox_socket` in section 10.
- The gateway's slot handling is one function (`acquireSlots`) shared by inference and runs; `readBody` takes a limit.
- CI: the Compose hardening check of `deploy/compose.yml` includes the `sandbox` profile ([commands/compose-hardening-check.md](commands/compose-hardening-check.md)).
- Docs: [platform-roadmap.md](platform-roadmap.md) phase 3, [MASTER-TODO.md](MASTER-TODO.md) section 11, [commands/node-entrypoint.md](commands/node-entrypoint.md), [features/gateway-metrics.md](features/gateway-metrics.md), [features/files-workspaces-agents-mcp-design.md](features/files-workspaces-agents-mcp-design.md) (D10) and the docs index.

### Verification
- Go gateway: `go vet ./...` and `go test -race ./...` pass. New `runs_test.go`: configuration limits, 33 hostile requests (shell strings, `..` and absolute paths, reserved and `LD_*` variables, oversized lists, unknown keys), the sandbox record parser (a record with a network is dropped), peer answers re-validated (foreign job id, wrong step count, bad hash, oversized output, unknown fields dropped), and end to end over the real attachment protocol (inline fallback, registry storage and download, a foreign key gets 404, 413 without a run, requirements, foreign evidence 502, busy 503, `ADMIN_ONLY` peers, the three `GATEWAY_EXEC` modes).
- Go node: `go vet ./...` and `go test -race ./...` pass. `internal/sandbox`: hostile job specs, evidence and archives, the clean environment, process-group kill at a timeout, output caps, symlink escapes during collection, archive limits, envelope checks (replay, foreign key, foreign gateway id, tampered payload, other command types), one job at a time, the info record, the socket-replacement stop, and the network check. `internal/node`: forwarding and relaying, refusal without a runner, origin policy before forwarding, one job at a time, five runner failures that fail closed, an unreachable runner, the configuration check and the capabilities record following the runner.
- `deploy/node-native-entrypoint.sh` run by hand: `sandbox_socket` is written for the Go node; a bad path or another language exits 2. `docker compose -f deploy/compose.yml config` passes with and without the `sandbox` profile.
- Docker in the cloud Linux container (2026-11-08, Docker 29.9.2, cgroup v1): images built from the repository's Dockerfiles with the same pinned base-image digests pulled from `mirror.gcr.io`, and dependencies supplied offline (Go modules and the hash-pinned Python wheels copied in; the Go node image's `apk add` line left out, which the static binary does not need). `deploy/compose.yml` with `--profile sandbox --profile test`, `NODE_LANG=go`, `GATEWAY_EXEC=all`, `SMOKE_SANDBOX=1`: smoke 24/24. The workspace `exec` check is new: the first run of the phase 4 dev-core image showed that a compiled program could not run, because Docker mounts a tmpfs `noexec` unless `exec` is written out. Without the sandbox profile: 15/15. The runner image exits 2 when started with a network. `scripts/compose-hardening-check.py --running`: every container passes, and the sandbox has seccomp filter mode and `no_new_privs` active. A run by hand stored its archive in the registry, listed both files with the right digests, and the download matched the SHA-256.
- Docker on the maintainer's PC: pending (the same profile with the unmodified Dockerfiles, plus the normal five-language matrix).

## 2026-11-08 - Go gateway: run workspace tools on a project's node copy (slice F2)

### Added
- Go gateway: `GET /v1/projects/{id}/workspace/tools` (viewer) lists the workspace tools, whether the copy's node offers each one now and whether the caller's role allows it. `POST /v1/projects/{id}/workspace/tools/{tool}` runs one on the project's node copy with `{arguments?, timeout_ms?}` and answers `workspace.tool_result` marked `untrusted: true`. Viewers may run read tools, editors also write tools. Guide: [features/node-workspace-tools.md](features/node-workspace-tools.md#calling-tools-through-the-gateway).
- Go gateway: its own tool table (`node_workspace_tools.go`: name, toolkit, kind, read or write, path arguments) and a runner per tool kind. `host` sends the signed `workspace_tool` to the node holding the copy; `sandbox` is reserved for the sandbox runner (platform roadmap phase 3) and answers 501 until it registers a runner.
- Go gateway setting `GATEWAY_WORKSPACE_TOOLS` (default `false`; needs `GATEWAY_WORKSPACE_SYNC`, the gateway refuses to start otherwise), also in the admin config wizard's schema.

### Changed
- Go gateway: a new copy or a delta of a project answers 409 `tool_in_progress` while a tool call on it runs; `waitResult` gained a deadline and context variant.
- Docs: [features/node-workspace-tools.md](features/node-workspace-tools.md) (gateway section, configuration, examples, errors, limits), [features/projects-and-workspaces.md](features/projects-and-workspaces.md) and [features/node-workspace-sync.md](features/node-workspace-sync.md) route and error tables, `P2P-AI-Gateways/SPEC.md`, the design record (F2 as built; F3, the Go node image with Node.js, next), [MASTER-TODO.md](MASTER-TODO.md) section 4, docs index.

### Verification
- `go vet ./...` clean, `gofmt -l` empty and `go test -race ./...` passing in `P2P-AI-Gateways/Go` (gateway 26 s). Ten new tests in `node_workspace_tools_test.go`: end to end, request checks, states (copy, delta and call exclusion), node capabilities (no tool host, read-only node, a node that lies about a write tool or pads its list past 64 entries), node answers (failures, unknown codes, wrong workspace or tool, no untrusted mark, no content, no answer, node leaves), tool kinds, node restart, gateway-wide cap, revoked approval and a client that hangs up.
- Mutation check: 41 faults seeded in the new gateway code and its hooks in copy, delta and config (6 rewritten so they compile). 40 make a test fail; 1 is equivalent (the reason code of a call whose client already left, seen only in the log). The first pass found 5 gaps (gateway-wide cap, restarted node, stale copy and unapproved node in the list, padded tool list), closed by the new tests.
- Docker check, `docker-compose.yml` with the Go gateway from this branch and the Go node of slice F1 on Node.js 22 (both containers non-root, read-only root file system, all capabilities dropped, `no-new-privileges`): a viewer listed, read, stat-ed and searched; a viewer's write got 403; an editor wrote, made a folder, moved and deleted; `../../etc/passwd`, `/etc/passwd` and a reserved `.p2p-tmp-` name got 400 before reaching the node; a missing file came back as 200 `is_error`; the delta committed the tool changes as version 2 (2 added, 1 deleted); tools on the refreshed copy answered with `base_version` 2. Calls took 0.3 to 0.8 s with the check's 1-second heartbeat. No errors in either log. Re-run on the final commit with the same results.
- `govulncheck` was not run (no new dependencies; standard library only).

## 2026-11-08 - Go node: workspace tools in a supervised MCP host (slice F1)

### Added
- Go node: the `fs-workspace` MCP toolkit, eight file tools for coding agents confined to one workspace folder: `list_files`, `stat_file`, `read_file`, `search_text` (read-only) and `write_file`, `make_directory`, `move_path`, `delete_path`. Plain Node.js with no npm packages, embedded in the node binary (`P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/`). Guide: [features/node-workspace-tools.md](features/node-workspace-tools.md).
- Go node: a supervisor and MCP client (`toolhost.go`). It starts the toolkit under the Node.js 22.13+ permission model with a minimal environment and, on Linux, an empty network namespace when allowed. It checks the protocol version, server identity and a pinned SHA-256 of the tool manifest, bounds messages, calls and time, pings the toolkit, and restarts it on crash with backoff and a crash-loop limit.
- Go node: signed command `workspace_tool {workspace_id, tool, arguments, timeout_ms, origin}` (NODE-SPEC section 3.4). The feature `tools_v1` and the capability `workspace.tools` are advertised while the toolkit runs.
- Go node config block `mcp_host` (`enabled`, `node_path`, `read_only`, `call_timeout_s`, `max_concurrent`, `max_output_bytes`, `network_isolation`). It is off by default.
- Node image entrypoint: `P2P_NODE_MCP_NODE_PATH` and `P2P_NODE_MCP_READ_ONLY` (Go node only) write the `mcp_host` block ([commands/node-entrypoint.md](commands/node-entrypoint.md)).

### Changed
- Go node: `p2pnode` now shuts the node down on every exit path, including `--print-capabilities`, so the toolkit process and its folder never outlive it.
- Docs: NODE-SPEC section 3.4 and section 10, the design record (decision D10 as built, slices F1 done and F2 next), [MASTER-TODO.md](MASTER-TODO.md) section 4, docs index.

### Verification
- Go node (`P2P-AI-Nodes/Go`, Go 1.24.7, Node.js 22.23.4): `go vet ./...` clean; `go test -race -count=1 ./...` passes (run repeatedly). New tests in `toolhost_test.go`: the pinned manifest, Node.js binary checks, handshake checks (wrong digest, server, version, protocol, a comma in a path), supervision with a misbehaving fake toolkit (non-JSON lines, oversized results, crashes, a crash loop, timeouts, requests from the toolkit, non-text content, the content cap, cancellation, environment and file access, network), ping and replacement of a hung child, the `workspace_tool` command (paths, read-only mode, policy, tool advertisement while down, deadlines) and a tool write followed by `workspace_delta`.
- Toolkit: `node --test test/*.test.mjs` in `toolkits/fs-workspace`: 18 of 18 pass (paths, schemas, every tool, links, quotas, protocol, permission model, workspace metadata, output cap).
- Seeded-fault (mutation) checks: 63 faults in `toolhost.go`, `workspace_tool.go`, `toolkits.go`, `server.mjs`, `tools.mjs` and `paths.mjs`. 60 are caught by the tests. The other 3 are equivalent: a leading `.` in a workspace id is already refused by the id pattern (Go and JS), and a `.` or `..` segment is already refused by the trailing-dot rule. The first pass found 6 gaps, now covered: replacing a hung child was untested (and is now hardened: `Ready()` turns false as soon as the child exits), the not-executable and not-a-file refusals, `openSame` on links and folders, the `read_file` length maximum, a linked workspace refused only by a later check, and `tools/call` before `initialize`. It also showed that a failed JS assertion could hang the run; the server tests now kill their servers and have deadlines.
- Docker (cloud, Docker 29.9.2): `docker-compose.yml` with the Go gateway and the Go node on a Node.js 22 Alpine image pinned by digest, hardening unchanged (user 10001, read-only root, all capabilities dropped, no-new-privileges), with `P2P_NODE_MCP_NODE_PATH` set. The node starts the toolkit (8 tools) and attaches. The toolkit runs as uid 10001 with no effective capabilities, `NoNewPrivs` 1, the environment `LANG` and `TZ` only, and every permission flag. As documented, Docker's default seccomp profile does not allow the network namespace, so `auto` runs without it and logs that. The tool tests and the toolkit tests also pass inside the same image with the same hardening, `--network none` and a `noexec` `/tmp`.
- `govulncheck` was not run (no access to the vulnerability database from the cloud session); `go.mod` is unchanged (standard library only). Node.js is supplied by the operator; check nodejs.org security releases for the version you install. The toolkit has no npm packages (`package-lock.json` lists none).

## 2026-11-08 - TypeScript and Rust gateways: the same routes; pulls that cannot be checked fail closed

### Added
- TypeScript gateway (`src/api_routes.ts`, `src/options.ts`) and Rust gateway (`src/server/api_routes.rs`, `src/options.rs`): the live per-key catalog (`/v1/models`, `/v1/models/{id}`, `/api/tags`, `/api/ps`, ETag), model allow-lists on keys (`models`), `/v1/completions`, `/v1/embeddings`, `/api/embed`, `/api/embeddings`, `/api/show` and admin `/api/pull` (local Ollama only), with the wire formats, controls and error codes of the Go and Python gateways. `GATEWAY_MAX_OUTPUT_TOKENS` (default 4096) caps every request's output, and generation options are type- and range-checked, as in Go and Python. All four gateways now have these routes ([features/gateway-api-routes.md](features/gateway-api-routes.md) section 2.9 lists the TypeScript and Rust differences).
- `/api/pull` result `digest_unverified` in all four gateways (see Changed).

### Changed
- All four gateways: when `/api/pull` asked for a digest and the local Ollama's model list cannot be read afterwards, the pull now fails with `digest_unverified` and the name stays out of routing for every digest until a later pull of it passes. Before, the answer was `unreachable` and the unchecked model was routed by the next refresh. The Go gateway also runs the local pull with a context the admin's disconnect does not cancel; the Rust gateway runs it in its own task.
- TypeScript and Rust gateways, with the trust levels from #69: the catalog counts only nodes at or above the key's `min_trust` (this replaces #69's simpler model list for `/v1/models` and `/api/tags`), and embeddings go only to nodes at or above the required level (`X-P2P-Trust` can raise it), answering 503 `no_eligible_node` with no fallback, as chat does. `POST /v1/admin/keys` takes `min_trust` and `models` together; `GET /v1/admin/keys` shows both.
- TypeScript gateway: the local Ollama refresh counts as a heartbeat (it recovers after transient errors), ignores error answers and keeps rejected models out of routing.
- Rust gateway: the HTTP client no longer follows redirects from nodes or the local Ollama (as the Go gateway); the local Ollama refresh is read through a 4 MiB limit; embedding slots and node in-flight counts are released by drop guards when a client disconnects; a state-file record with the id `admin-root` is ignored. Metrics route classes cover the new routes in both gateways.
- Docs: `P2P-AI-Gateways/README.md` parity matrix (all yes), `SPEC.md`, the TypeScript and Rust READMEs (route examples; the Rust key example used a wrong field name, `monthly_tokens`, now `monthly_token_cap`), [protocol-and-api.md](protocol-and-api.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) R-009 and R-020, [MASTER-TODO.md](MASTER-TODO.md) section 3.

### Verification
- TypeScript: `npm test` 43 tests pass (11 in `tests/api_routes.test.ts`, one of them for trust levels). Nine mutation checks each make a test fail (the inference allow-list check, the output cap, the rejected-model filter, the vector validation, the catalog's online/failure filter, the show field filter, the unverified-pull rejection, the catalog's trust filter, the embeddings trust level).
- Rust: `cargo test` passes (12 new tests in `tests/api_routes.rs`, 8 unit tests of which 5 are new, the 28 e2e tests), `cargo clippy --all-targets -- -D warnings` and `cargo fmt --check` clean. Thirteen mutation checks each make a test fail, including running the pull without its own task (the disconnect test: the digest check must still run and delete the model when the admin's client gives up) and dropping either trust filter.
- All four suites rerun after replaying the work onto `main` after #45 and #69.
- Go: `go vet` and `go test -race ./...` pass with the new unverified-pull case; removing the rejection makes it fail. Python: 47 tests pass (1 skipped); removing the rejection makes the new case fail.
- Docker run on the maintainer's PC (2026-11-08, 18:37 to 18:48 UTC, head 98a7341), `scripts/p2p.py docker-p2p --model llama3.2:1b` with the Python and Go node images: both exit 0, 215 PASS and 0 FAIL each, smoke 22/22, including the route checks (`/api/ps`, `/api/show`, completions through the node, embeddings). This covers the Go and Python gateway changes (`digest_unverified`); afterwards no containers were left and the volume and network lists were unchanged.
- Not yet run in Docker for the TypeScript and Rust gateways (the PC Docker runs use the Go gateway image).

## 2026-11-08 - Go gateway and Go node: bring a node copy's changes back as a new project version (slice D2b)

### Added
- `POST /v1/projects/{id}/workspace/sync/delta` (editor): the node that holds the project's ready copy gets a signed `workspace_delta` command, uploads every new or changed file to the new node-port route `POST /v1/node/files` under a per-collection grant, and reports deleted paths and the digest of its whole tree. The gateway checks the answer, waits for the malware scan, and commits the changes as the next version. `GET …/workspace/sync` shows the result under `delta` (`committed`, `unchanged`, `conflict`, `failed`). After a commit the copy is moved to the new version, built from the files the node already has. Guide: [features/node-workspace-sync.md](features/node-workspace-sync.md), section "Bringing changes back"; NODE-SPEC section 3.4 (`workspace_delta`, feature `delta_v1`).
- Version check per path: when the project moved on since the copy, the node's changes are applied on top only if none of the paths it touched changed on the gateway meanwhile; one path changed on both sides commits nothing (`conflict`, with the paths). Paths where the gateway already has the node's result are skipped.
- Go node: `workspace_delta` walks the copy without following links, compares it with the manifest it saved when it built the copy, and uploads the changes.

### Changed
- Go gateway: the copy start was moved into `startSync` and the result wait into `waitResult` (`node_workspace.go`), so a committed delta can refresh the copy; no change in behaviour for `POST …/workspace/sync`. A copy cannot start while a delta of the same project runs (409 `delta_in_progress`).
- Node error codes shown to users now also include `not_found` and `failed_precondition`.
- Go gateway: each copy's node-online poll interval is read once when node attachment starts, and copy goroutines are tracked with the upload workers, so `Close` waits for them (they end at once when the gateway stops). Found by the race detector in the new tests.
- Docs: [features/projects-and-workspaces.md](features/projects-and-workspaces.md) route table, `P2P-AI-Gateways/SPEC.md`, [MASTER-TODO.md](MASTER-TODO.md) section 4, the design record (decision D7 as built, slice D2b done), docs index.

### Verification
- `go vet ./...` and `go test -race -count=1 ./...` pass in `P2P-AI-Gateways/Go` (three full runs in a row) and in `P2P-AI-Nodes/Go`; the delta and sync tests also passed 8 repeated race runs (`-count=8`). New tests: `node_workspace_delta_test.go` (gateway: commit, merge, 17 answer checks, upload route, quota, roles, scan, late upload, change cap, project delete) and `workspace_delta_test.go` (node).
- Mutation checks: 52 seeded faults (36 gateway, 16 node), for example accepting a stale copy, a grant for any peer, no digest or quota check, a missing tree digest, no scan wait, following links, no case check. All 52 are caught by the tests.
- Local run of the two binaries on loopback: edits in the node's copy committed as version 2 (1 added, 1 modified, 1 deleted) and the copy moved to version 2 with both files reused; a path changed on both sides gave `conflict` with that path and nothing committed; a link in the copy gave `failed_precondition` with nothing uploaded.
- Docker check on `docker-compose.yml` (Go gateway and Go node as run there: user 10001, read-only root, all capabilities dropped, no-new-privileges; test images from the static binaries, no Ollama): an unchanged copy gave `unchanged`; changes made inside the node container were committed as version 2 and the copy refreshed by itself (0 fetched, 2 reused); a viewer got 403 `forbidden` and an outsider 404; the node upload route without a session gave 401 and the API port 404; a conflict and a link behaved as in the local run; deleting the project removed the node copy and left 2 records; no panics or internal errors in the logs.
- `govulncheck` was not run (no access to the vulnerability database from the cloud session); neither module's `go.mod` changed (standard library only). Run `govulncheck ./...` in both module folders.

## 2026-11-08 - Peer capability records and requirements routing (platform roadmap phase 2)

### Added
- Capability record v1: every node (Go, Python, TypeScript, Rust, C++) reads an optional `platform_file` (JSON, at most 16384 bytes, `capabilities_version` 1) and sends it as `platform` in its capabilities message. A bad file is a config error (exit 2). Shared conformance vectors `platform_file` in `P2P-AI-Nodes/spec/vectors.json` (generated by `spec/gen_vectors.py`); every language's tests consume them. NODE-SPEC sections 3 and 10.
- `deploy/probe-platform.sh`: writes the record for the container it runs in (OS, architecture, and the versions of `python3`, `node`, `go`, `rustc`, `gcc`, `g++`, `clang`, `java` and their tools). Copied into all five node images; the entrypoint runs it when `P2P_NODE_PLATFORM=auto` (the default). `P2P_NODE_PLATFORM=off` sends none; an absolute path sends the operator's own file. Passed through in `docker-compose.yml`, `deploy/compose.yml` and `deploy/peer-node/compose.yml`. Documented in [commands/probe-platform.md](commands/probe-platform.md).
- Go gateway: validates the record field by field (`platform_caps.go`), stores it as `self_reported`, lists it at `GET /v1/peers/capabilities` (any API key; no peer ids or hardware), and routes chat requests with a `requirements` object (`languages` such as `python>=3.12`, `tools`, `os`, `distro`, `arch`, `mcp_toolkit`) only to peers that meet them. No match is a 503 that names the requirements; an unknown key is a 400. Documented in [features/peer-capabilities.md](features/peer-capabilities.md) and `P2P-AI-Gateways/SPEC.md`.
- `deploy/smoke.py`: checks the listing (one peer, record v1, `linux`, `self_reported`), a request with met requirements (200), unmet requirements (503) and an unknown requirements key (400). Skipped when the gateway has no listing (404).

### Changed
- Docs: [platform-roadmap.md](platform-roadmap.md) (section 3 and phase 2), [MASTER-TODO.md](MASTER-TODO.md) section 11, [commands/node-entrypoint.md](commands/node-entrypoint.md), [configuration/docker-compose.md](configuration/docker-compose.md), [configuration/peer-node-compose.md](configuration/peer-node-compose.md) and the docs index.

### Verification
- Go gateway: `go vet ./...` and `go test ./...` pass; new `platform_caps_test.go` (valid record; 10 hostile or malformed records dropped; requirement parsing with 5 refused inputs; 13 match/no-match cases; deny by default for a node without a record; end to end over the real attachment protocol: no record means 503, a record makes the request route on both APIs, unmet is 503, an unknown key 400, the listing needs a key and shows no peer id, a record with HTML in it is dropped whole and never reaches the listing; the probe script's output on the test host is accepted).
- Nodes: Go `go test ./...`; Python 75 passed, 1 skipped; TypeScript 71/71; Rust `cargo test` all pass; C++ 42/42 (`p2pnode_tests`, built locally against the same pinned library versions).
- `deploy/node-native-entrypoint.sh` run by hand with the Python node: `platform_file` written into `node.json`, which stays valid JSON; an unreadable or invalid `P2P_NODE_PLATFORM` exits 2. `docker compose config` passes for all three Compose files.
- Docker in the cloud Linux container, commit 08d17ea (2026-11-08, Docker 29.9.2): `deploy/compose.yml` with the mock Ollama for all five node images, approval off (smoke 15/15 each) and on (20/20 each), including the four capability checks. Images were built from the repository's Dockerfiles with the same pinned base-image digests pulled from `mirror.gcr.io` and with dependencies supplied offline (Go modules, hash-pinned wheels, the npm cache and vendored crates from the lockfiles; the C++ build used host-assembled FetchContent sources and the system zlib; `apk`/`apt` lines that only add CA certificates were left out or run through the session proxy). `deploy/probe-platform.sh` gives a valid v1 record in every image with no network and a read-only root. `scripts/compose-hardening-check.py --running` passes. The PR records which parts ran there.
- Docker in the cloud Linux container again on b85f9c1 (main 5d59aee merged in): `deploy/compose.yml` with the mock Ollama for all five node images, approval off 22/22 and on 27/27 each; `compose-hardening-check.py --running` passes.
- Docker on the maintainer's PC 2026-11-08 (b85f9c1, `docker-p2p --model llama3.2:1b`, Windows Docker Desktop): python, go, typescript, rust and cpp node images 215 PASS / 0 FAIL each (smoke 22/22). Every run removed its own Compose project.

## 2026-11-08 - Go gateway and Go node: nodes delete workspace copies the gateway no longer lists (slice D2a)

### Added
- Keep-list: each time a Go node starts a session, the gateway sends it a signed `workspace_prune` command listing the workspace copies it sent to that node. The node deletes every other copy that workspace sync made (`prj-<id>` folders, their manifests and leftovers), never other workspaces, and skips a copy that is being built. This removes copies of projects deleted while the node was away, copies of projects that moved to another node, and copies from before a gateway restart. Node capability feature `prune_v1`; NODE-SPEC section 3.4. Guide: [features/node-workspace-sync.md](features/node-workspace-sync.md), section "Keep-list".
- When a project's copy moves to another node, the gateway sends `workspace_drop` to the node that held it, if that node is still attached.
- Gateway helpers `grantFiles` and `revokeGrant` (`node_workspace.go`), so other signed commands that carry file references (planned: job inputs) use the same per-command fetch grants.

### Fixed
- Go gateway: `Close` now waits (up to 5 s) for the upload sweep and malware-scan workers, and a scan in progress is cancelled on shutdown without recording a result (the file stays pending and is scanned at the next start). Before, a worker could still write into the data directory after shutdown. Gateway tests now close each test gateway before its temporary directory is removed; this ends an intermittent `TempDir RemoveAll cleanup: directory not empty` failure (about 1 in 7 full runs), reported by the admin GUI thread.

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go` (new `node_workspace_prune_test.go`: keep-list contents, once per session, only for `prune_v1` nodes, oversized list not sent, drop on move and none for a node that keeps the project, grant helpers incl. another peer, another owner, revoked and expired grants; new `gateway_close_test.go`) and in `P2P-AI-Nodes/Go` (new `workspace_prune_test.go`: removal in every form, kept copies, job and wrongly named folders untouched, busy copy skipped, eight malformed lists deleting nothing, policy gate). The full gateway suite passed 12 runs in a row.
- Mutation checks: 22 of 22 seeded faults make a test fail.
- Real binaries on loopback: two projects copied to a Go node, gateway restarted, the node reattached and logged `prune removed 2`, the job workspace stayed. Docker check on `docker-compose.yml` (Go gateway and Go node test images from this commit's binaries, hardened as in the repo): the D1 steps all pass again, and the keep-list is sent on each node session.

## 2026-11-08 - Go gateway scheduler: node states, per-GPU VRAM reservations, scored placement, idle unload

### Added
- Go gateway scheduler (`P2P-AI-Gateways/Go/internal/gateway/scheduler.go`), documented in [features/gateway-scheduler.md](features/gateway-scheduler.md):
  - Memory ledger per node and per GPU. Attached nodes are fitted per reported GPU (capped at the approved `max_vram_gb`); a model must fit on one GPU; capacity is never added up across GPUs or peers. Loaded models reported by attached nodes (with `vram_bytes`) are booked as residents.
  - Atomic reservations: memory is reserved under the registry lock right before a request is sent, and re-checked, so concurrent requests cannot over-allocate a GPU. Requests for a resident model share it; idle models are evicted least recently used first; a node's `max_loaded_models` is respected.
  - Node states `offline`, `quarantined`, `draining`, `provisioning`, `busy`, `ready`, shown in `GET /v1/status` together with per-device `total_gb` / `reserved_gb` / `free_gb`, resident models, measured tokens/s and failure rate.
  - Scoring inside a tier by model affinity, free memory, queue, measured speed (Ollama `eval_count` / `eval_duration`) and failure rate. `POST /v1/admin/scheduler/explain` shows every candidate's breakdown and every excluded node's reason; admin reads of `GET /v1/jobs/{id}` include `schedule` for the node that served the job.
  - `POST /v1/admin/nodes/state` (admin): drain, quarantine or clear a node by name; kept across re-registration.
  - Idle-TTL unload policy: `GATEWAY_MODEL_IDLE_TTL_SEC` (default 900, 0 = off). Attached nodes get a signed `unload_model` for idle models, except their last loaded one.
  - `GATEWAY_NODE_QUARANTINE_SEC` (default 30) and `GATEWAY_NODE_MAX_INFLIGHT` (default 0 = no cap). All three are range-checked at start-up and passed through by the root `docker-compose.yml`.

### Changed
- A node with 3 request failures in a row is now quarantined for `GATEWAY_NODE_QUARANTINE_SEC`; before, its next heartbeat put it straight back into routing. A success also resets the failure count now.
- Candidate order inside a tier is the scheduler score instead of "fewest requests in flight"; tier order (`climb`, `tiered`) is unchanged. In `tiered` mode the final-stage sort keeps the score order inside a tier.
- `Node.CanServe` now checks one device (not the node total) and `Registry.AddInflight` is kept for request types that do not reserve model memory, so callers outside the chat path keep working.
- When every candidate is full at the moment of sending (reservations taken by concurrent requests), the answer is `503 no_capacity` with `Retry-After` instead of sending the request anyway.
- Docs: `P2P-AI-Gateways/SPEC.md` (variables, endpoints, routing), [configuration/docker-compose.md](configuration/docker-compose.md), [MASTER-TODO.md](MASTER-TODO.md) section 6 (three items `[~]` until the Docker run), docs index.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass. New `scheduler_test.go` (16 tests): 50 concurrent reservations for different models on one 10 GB GPU, only one succeeds; two 8 GB GPUs refuse a 13 GB model; sharing, LRU eviction and the loaded-model cap; quarantine (heartbeat does not lift it, expiry, admin clear); drain survives re-registration; `GATEWAY_NODE_MAX_INFLIGHT`; score order and explanation fields; idle TTL on HTTP and attached nodes (last model kept, unloading model not routed, failed unload recovers); speed EWMA; device clamping; config ranges; the admin routes (auth, validation, job explanation admin-only, status fields, 503 when nothing is routable); and an attached node with two GPUs that receives a correctly signed `unload_model` by digest.
- The admin GUI's config wizard (`configSchema` in `admin_ui.go`) lists the three new settings with the same ranges as `Config.Validate`; `TestConfigSchemaMatchesConfig` passes.
- Docker run on the maintainer's PC 2026-11-08 (`1613a25` on main `0980834`): `docker-p2p --model llama3.2:1b` with the python and go node images 207/0 each, `deploy/compose.yml` with the Go node and node approval on 23/23. No containers, volumes or networks were left behind.

## 2026-11-08 - Gateway admin GUI: cluster map, live jobs, node approvals, config wizard

### Added
- Go gateway `/admin` page rebuilt with six tabs: overview, cluster map (SVG of the tiers climbing to the apex and the distributed cluster, one dot per node by health and load), live jobs (refreshed every 2 s), node approvals (approve with limits, update, revoke; from PR #38), API keys, and a config wizard with home lab, small team and public presets that produces a `.env`. Documented in [features/gateway-admin-gui.md](features/gateway-admin-gui.md).
- Admin API: `GET /v1/admin/jobs`, `GET /v1/admin/config/schema`, `POST /v1/admin/config/validate` (runs the start-up rules on proposed settings without reading files or applying anything). Listed in `P2P-AI-Gateways/SPEC.md`.
- `admin_ui_test.go`: deny-by-default for known and unknown admin paths, page headers and no inline code, job list, schema-vs-config drift check, every preset validates, validator bad-input, no-echo and no-file-read cases.

### Changed
- Every `/v1/admin/*` path, `/v1/status` and `/api/pull` now needs an admin key before any route code runs (`adminGuard`); unknown admin paths answer 401/403 instead of 404 to non-admins.
- Admin page CSP is now `default-src 'none'` with explicit `'self'` sources; CSS moved to `/admin/app.css` (the old inline `<style>` was blocked by the old CSP). The admin key is kept in page memory instead of `sessionStorage` and is cleared after 15 minutes without input.
- `config.go`: `ConfigFromEnv` split into `parseEnv` and `Validate`, and `Validate` into `validateRules` (no I/O) plus the TLS file load; behaviour at start-up is unchanged.
- Docs: GUI-PLAN.md, [gui-roadmap.md](gui-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md) (item ticked, follow-ups listed), `P2P-AI-Gateways/Go/README.md`, the docs index.

### Verification
- `go vet ./...` and `go test ./...` in `P2P-AI-Gateways/Go` pass (6 new tests).
- The real gateway binary with three registered nodes and node approval on, driven by headless Chromium: all six tabs load with no console or CSP errors; the public preset with generated secrets passes the check; a negative rate is refused with its range; Disconnect clears the session.
- Docker on the maintainer's Windows 11 / Docker Desktop, commit `bac3a59` (on main `a88c23c`): `scripts/p2p.py docker-p2p --model llama3.2:1b` 207 PASS / 0 FAIL with the Python node and 207 PASS / 0 FAIL with the Go node; `deploy/compose.yml` with the Go node and approval on 23/23. Cleanup checked.
- Docker in a cloud container, same commit: `deploy/compose.yml` with the Python node, approval off 18/18 and approval on 23/23 (images built through the sandbox proxy with harness-only Dockerfile copies; the Go node image needs Alpine packages the sandbox cannot reach, so it ran on the PC).
- Rebased onto main `62ffe2e` before merging (#68, #72; the wizard schema gained `GATEWAY_WORKSPACE_SYNC`); Go tests pass again on the merged code.

## 2026-11-08 - Trust levels in the Python gateway

### Added
- `P2P-AI-Gateways/Python` now has the trust levels the TypeScript and Rust gateways got in PR #69 ([features/gateway-trust-levels.md](features/gateway-trust-levels.md)): `GATEWAY_NODE_TRUST`, `GATEWAY_DEFAULT_MIN_TRUST`, the private static node, `POST /v1/admin/nodes/{id}/trust`, key `min_trust` (state file too), the `X-P2P-Trust` header, the filter on every routing stage, 503 `no_eligible_node`, `trust` on jobs and in `GET /v1/status`. The live catalog (`/v1/models`, `/v1/models/{id}`, `/api/tags`, `/api/ps`, `/api/show`) lists only models that nodes at or above the key's level serve, and embeddings follow the chat routing rule.
- `P2P-AI-Gateways/Python/tests/test_trust.py`: 8 tests.

### Fixed
- Python gateway: the maintenance loop iterated over the live node table while it waited on the local Ollama, so a node that registered at that moment raised `RuntimeError: dictionary changed size during iteration` and that pass skipped the rebalance and the key save. It now iterates over a snapshot.

### Changed
- [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) section 9, [public-network.md](public-network.md), [MASTER-TODO.md](MASTER-TODO.md) section 12, the gateway README parity matrix, the Python README and `.env.example`: Python is listed as done; only the Go gateway remains.

## 2026-11-08 - Go gateway and Go node: copy a project workspace to a node (slice D1)

### Added
- Go gateway: `POST /v1/projects/{id}/workspace/sync` (editor) copies the project's current workspace version to an attached Go node; `GET` (viewer) shows the state of the last copy (`none`, `pending`, `ready`, `failed`, `stale`). The gateway sends a signed `workspace_materialize` command with every file's path, size and SHA-256 and a one-off fetch grant; the node downloads the files from the new node-port route `GET /v1/node/files/{file_id}` (session token plus `X-P2P-Grant`). Asking again for the same version on the same live node answers at once. Deleting a project, or the operator purge, sends `workspace_drop` to the node holding the copy. Off by default: `GATEWAY_WORKSPACE_SYNC=true` turns it on and needs `GATEWAY_NODE_LISTEN`. Guide: [features/node-workspace-sync.md](features/node-workspace-sync.md).
- Go node: `workspace_materialize` and `workspace_drop` commands, and the `workspace` capability (`features: ["sync_v1"]` plus its file-count and size limits). The node re-checks every path and size, reuses files it already holds with the same digest, verifies every byte, builds the tree in a hidden folder and swaps it in only when complete. Specified in `P2P-AI-Nodes/spec/NODE-SPEC.md` section 3.4.

### Changed
- Go node: every `workspace_*` and `archive_*` command now passes a policy decision (`WORKSPACE`: mode not `DISABLED`, trusted gateway, origin allowed by the node's mode) before it runs. Before, these commands skipped policy; a node in `PRIVATE` mode now refuses them unless the origin is `owner`.

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go` (5 new tests in `node_workspace_test.go`: end to end with roles, ten refused fetches and a damaged record, failures and error codes, a node restart before and during a copy, settings) and in `P2P-AI-Nodes/Go` (3 new tests in `workspace_sync_test.go`: reuse and swap, 401/403/404/409/429/500 handling, a tampered and an oversized download, 25 refused commands plus limits and the busy lock, the policy gate).
- Mutation checks: 47 of 47 seeded faults in the new gateway and node code make a test fail.
- The real gateway and Go node binaries on loopback: a first copy (2 fetched), the same version answered at once, version 2 (1 fetched, 1 reused), node files equal to the uploads with mode 0600, a fetch without a session refused with 401, the node copy removed after the project was deleted; log lines carry ids and counts only.

## 2026-11-08 - Web app: project instructions on the APIs, Getting started page, public support page

### Added
- R-030: the OpenAI- and Ollama-compatible routes (`/api/v1/chat/completions`, `/api/chat`, `/api/generate`) accept an `X-P2P-Project` header or a `p2p_project` body field naming one of the caller's projects. Its instructions go first as a system message, its temperature and output length fill in what the request leaves out, and usage is recorded against the project. The Projects page shows each project's header line, and **Open chat** opens the chat with the project selected. [features/project-instructions.md](features/project-instructions.md).
- R-031: **Getting started** page (`/app/welcome`) with live progress from `GET /api/onboarding` (booleans only). New registrations land there; admins also get the operator checklist. [features/onboarding.md](features/onboarding.md).
- R-036: public **Support the network** page (`/support`): hardware per cluster, how to join in gateway and built-in mode, what runs on a contributor's machine and how it is protected, other ways to help, and the project's parts. Optional `SUPPORT_CONTACT` (Compose: `WEB_SUPPORT_CONTACT`). [features/support-page.md](features/support-page.md).
- Tests: `tests/unit/projects-onboarding.test.ts` (14: header and body field, defaults, usage attribution, BOLA, malformed ids, project delete, onboarding steps, contact-link schemes); e2e checks for the Getting started flow, the project header and preselect, and the public support page (no CSP violations, no live data).

### Changed
- The landing page shows the cluster catalog's names and minimum hardware instead of fixed text that disagreed with it (it said 24 GB for the apex cluster; the catalog says 64 GB), and its second button goes to `/support`.
- The web chat route uses the same `applyProject` helper as the APIs (same behaviour).
- Tool-call ids that the client leaves out are now made from `crypto.randomUUID()` instead of `Math.random()`.

### Fixed
- Deleting a project deleted its chats (`ON DELETE CASCADE` with foreign keys on), although the Projects page says they are kept. They now move to "Chats".

### Verification
- Node 26.13.0: `npm run lint` (0 errors), `npm run typecheck`, `npm test` 93/93, `npm run build`, Playwright 16/16 against the production build.
- Mutation checks, each caught by the new unit tests: owner check removed from the project lookup, chat detach removed from project delete, contact-link scheme allow-list widened, header/body mismatch check removed, blank-instructions check removed, request temperature no longer winning (6/6).

## 2026-11-08 - Go gateway: retention and data deletion

### Added
- Retention settings `GATEWAY_FILE_RETENTION_SEC` (uploads) and `GATEWAY_ARTIFACT_RETENTION_SEC` (job outputs registered without their own lifetime). Both default to 0, which keeps files until deleted as before; otherwise 3600 to 315360000 whole seconds, checked at start-up. Workspace files never expire on their own. Documented in [features/retention-and-data-deletion.md](features/retention-and-data-deletion.md).
- Operator routes (admin key): `GET /v1/admin/keys/{key_id}/data` (what a key holds on this replica), `DELETE /v1/admin/keys/{key_id}/data` (delete its upload sessions, files, artifacts, owned projects with every record, snapshot and session, and its memberships; works for deleted keys; reports `complete` and anything it could not remove), `GET /v1/admin/projects` (metadata of every project, `?owner=`, `?orphaned=1`, `?limit=`, `?offset=`) and `POST /v1/admin/projects/{id}/owner` (give a project to another existing user key).

### Changed
- `DELETE /v1/admin/keys/{id}` also returns `data_kept`, the data the revoked key still holds.
- Deleting a project removes its workspace records in one pass and one index write, and logs records it could not remove.

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go`, with 6 new tests in `admin_data_api_test.go` (admin-only access on all four routes, malformed ids, a full purge with a content file that cannot be removed and a retry, another key's project and a bystander's file surviving, the index reloaded from disk, a project file that cannot be removed, list filters, paging and order, six refused transfer targets, the project cap, quota moving with a transfer, retention settings and expiry of each record kind) and 1 in `internal/uploads` (purge of busy, open and completed sessions, another owner untouched, restart).
- Mutation checks: 38 of 38 seeded faults make a test fail.
- The real gateway binary on loopback with the examples from the feature page: a 60 s retention refused at start-up; an upload kept for 86400 s; summary, key delete with `data_kept`, orphan list, transfer (the admin key refused as target), the new owner reading the workspace file, purge (`complete: true`, the upload's content file and the staged session gone, the workspace copy kept), user keys refused with 403; the audit log lines carry ids and counts only.

## 2026-11-08 - Python gateway: the same routes; generation options bounded in Go and Python

### Added
- Python gateway (`P2P-AI-Gateways/Python/p2p_gateway/api_routes.py`): the live per-key catalog (`/v1/models`, `/v1/models/{id}`, `/api/tags`, `/api/ps`, ETag), model allow-lists on keys (`models`), `POST /v1/completions` (streaming and not), `/v1/embeddings`, `/api/embed`, `/api/embeddings`, `POST /api/show` and admin `POST /api/pull` (local Ollama only, as this gateway has no attached nodes). Same wire formats and error codes as the Go gateway. [features/gateway-api-routes.md](features/gateway-api-routes.md) section 2.8 lists the differences.
- Go and Python gateways: `GATEWAY_MAX_OUTPUT_TOKENS` (default 4096, 1 to 1000000) is the default and the cap for the tokens one request may generate. It is shown in `GET /v1/status` as `limits.max_output_tokens`.

### Changed
- Go and Python gateways: generation options are validated on every inference API (`options.go`, `options.py`): output tokens, temperature (0 to 2), top-p (0 to 1), top-k (0 to 1000), seed (integer), num_ctx (1 to 131072), stop (≤ 4 strings for OpenAI APIs, ≤ 16 for Ollama, ≤ 200 bytes each). Invalid values now get 400; before, some were ignored and others reached the node unchecked. `max_tokens`/`num_predict` that are absent, `-1`/`-2` or above the cap are set to the cap. OpenAI chat now also forwards `seed` and `stop`. Found by the gateway fuzz tests of the production-readiness work.
- Go and Python gateways: a local Ollama model that fails the `/api/pull` digest check is kept out of routing and the catalog before it is deleted, and stays out if the delete fails. That case now answers `digest_mismatch_not_removed` and logs a `SECURITY` line.

- Python gateway metrics: the new routes are counted under the existing `inference`, `models` and `admin` route classes, as in the Go gateway (no new labels).

### Fixed
- Python gateway: the gateway's own Ollama never recovered from three failed requests, because the `/api/tags` refresh did not clear its failure count. The refresh now counts as a heartbeat, as in the Go gateway.

### Verification
- Python: `python -m unittest discover -s . -t . -p "test_*.py"` in `P2P-AI-Gateways/Python`: 39 tests pass (1 skipped, the live-Ollama test), 11 of them new in `tests/test_api_routes.py`. Mutation checks: removing the inference allow-list check, the vector validation, the catalog's online/failure filter, the single-pull guard, the `/api/show` field filter or the digest check each makes a test fail.
- Python, local run (cloud session): the real gateway process with `deploy/mock_ollama.py` as its Ollama. Catalog, ETag 304, `/api/show`, streamed `/v1/completions` (text_completion events, finish reason, usage, `[DONE]`), allow-listed key (404 outside the list), `/api/pull` (user key 403, success, digest mismatch) behave as documented. This run found the local-Ollama recovery bug above. Non-streamed calls could not be checked this way because the mock always streams.
- Go: `go vet ./...` and `go test -race ./...` pass with 3 new tests in `options_test.go` and the extended `TestPullLocal` (failed delete). Mutation check: dropping the output cap makes a test fail.

## 2026-11-08 - Go gateway: live per-key model catalog, completions, embeddings, show, ps and admin pull

### Added
- Go gateway: `GET /v1/models`, `GET /api/tags` and the new `GET /api/ps` come from a live catalog: a model is listed only while an online, healthy node that routing would pick serves it, so a node that stops heartbeating drops out at its heartbeat timeout. Entries carry a `p2p` extension (`providers`, `clusters`, `digests`, `embeddings`), and answers have an `ETag` (`If-None-Match` → 304). New `GET /v1/models/{id}`.
- API keys can carry a model allow-list (`models` on `POST /v1/admin/keys`: names or `prefix*`, at most 64). The catalog, chat, generate, completions, embeddings and `/api/show` all apply it; a refused model answers 404 like an unknown one. `GET /v1/admin/keys` shows it.
- `POST /v1/completions` (legacy OpenAI text completion), streaming and not, through the normal routing, quota and metering path.
- `POST /v1/embeddings` (float or base64), `POST /api/embed` and `POST /api/embeddings`: HMAC-signed `/api/embed` calls to HTTP nodes with failover, validated vectors and metered prompt tokens.
- `POST /api/show`: metadata from the gateway's own Ollama (without `modelfile` and `license`), or a minimal answer from the catalog.
- `POST /api/pull` (admin): signed NODE-SPEC `load_model` to chosen attached peers, and/or a pull into the gateway's own Ollama with a digest check (a mismatching model is deleted). One pull at a time.
- [features/gateway-api-routes.md](features/gateway-api-routes.md).
- `deploy/smoke.py`: seven checks for the new routes while the node is routed (catalog, `/api/ps`, `/api/show`, completions through the node, embeddings 503 for attached-only models, user key refused on `/api/pull`, model-limited key). Documented in [commands/p2p-docker-smoke.md](commands/p2p-docker-smoke.md).

### Changed
- Chat and embeddings share one concurrency-slot helper (`acquireSlots`); behaviour unchanged.
- Metrics: the new routes are counted under the existing `inference`, `models` and `admin` route classes (no new labels).
- Docs: `P2P-AI-Gateways/SPEC.md` (auth and endpoint table), `P2P-AI-Gateways/README.md` parity matrix, [protocol-and-api.md](protocol-and-api.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) R-009 and R-020, [MASTER-TODO.md](MASTER-TODO.md) section 3, the docs index.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass, with 13 new tests in `api_routes_test.go` (catalog filtering and allow-lists, allow-list validation and fail-closed loading, stale and failing nodes, ETag, attached-node digests, `/api/show` field filtering, completions non-stream, stream and refusals, embeddings formats, metering, failover and validation, attached-only 503, local and attached pull, digest mismatch, one pull at a time). Mutation checks: removing the inference allow-list check, the catalog's online/failure filter, the vector validation or the single-pull guard each makes a test fail.
- Local run (cloud session, 2026-11-08): the real gateway binary, the real Python node and `deploy/mock_ollama.py`. `deploy/smoke.py` 18/18 (the seven new checks included). `/api/pull` against the real node: an already installed model loads (digest taken from the catalog); with `allow_pull: false` a new model is refused (`permission_denied`); with `allow_pull: true` a wrong digest is refused (`invalid_argument`) and the right one is pulled and appears in `/v1/models` at once.
- Docker run on the maintainer's PC (2026-11-08, 12:22 to 12:33 UTC, head 61b1f59), `scripts/p2p.py docker-p2p --model llama3.2:1b` with the Python and Go node images: both exit 0, 179 checks passed and 0 failed each, including the seven new smoke checks (live catalog, `/api/ps`, `/api/show`, completions through the node, embeddings 503 for attached-only models, user key refused on `/api/pull`, model-limited key). Not yet run with a real embedding model.

## 2026-11-08 - Go gateway: projects, versioned workspaces and snapshots

### Added
- Projects (`/v1/projects`): an owner plus members with the role `editor` or `viewer`; a key that is not a member gets 404. Documented in [features/projects-and-workspaces.md](features/projects-and-workspaces.md).
- Versioned workspaces: `POST /v1/projects/{id}/workspace/commit` applies adds (`file_id`), copies or renames (`copy_from`) and deletes together, only on the current `base_version` (409 `version_conflict` otherwise). Files are copied into records owned by the project, which `/v1/files` cannot reach. List and read with `GET /v1/projects/{id}/workspace`, `.../workspace/files` and `.../workspace/files/{path}` (`?download=1` or `HEAD` for content, with Range and ETag).
- Snapshots (`POST`, `GET .../snapshots`, `DELETE .../snapshots/{id}`), restore (`POST .../restore`, version-checked) and project ZIP exports (`POST .../exports`, current version or a snapshot, workspace paths kept as entry names).
- Sessions inside a project (`POST`, `GET .../sessions`, `GET /v1/sessions/{id}`); records only until agent runs (slice E).
- Workspace path rules: relative allow-list grammar; Windows device names refused as Windows judges them (`nul.tar.gz`, `CON .txt`, `COM¹`); no two paths that collide on a case-insensitive file system; no Unicode letters that have a second equivalent spelling.
- Metrics and access-log route class `projects` for `/v1/projects*` and `/v1/sessions/*`.

### Changed
- The per-key upload quota also counts the workspace records of projects the key owns (also when an editor commits).
- ZIP export entry names and the `SHA256SUMS` name are now made unique with the same case folding as workspace paths (catches `ſ`/`s` and the Kelvin sign, which lower-casing missed), and a Windows device name is judged by the text before the first dot (`NUL.tar.gz` was not prefixed before). `COM0`, `LPT0` and `COM¹`-`COM³`, `LPT¹`-`LPT³` were added to the device list.
- Stored upload filenames replace letters that have a second equivalent spelling (for example the Angstrom sign) with `_`.
- Gateway tests use a temporary directory for attachments and workspaces; before, tests that did not set them wrote to the production default `/data/...`, which also fails for a developer who is not root.

### Verification
- `go vet ./...` and `go test -race ./...` (three runs) pass in `P2P-AI-Gateways/Go`, with 11 new tests in `projects_api_test.go`: roles and outsiders, member validation, 40 unsafe paths, case and Unicode collisions, file-versus-directory, stale versions, malformed commits, moves, quarantined sources, owner quota with rollback, snapshot reference counts and the snapshot cap, six kinds of tampered snapshot file, project exports, sessions, project delete, store reload and corrupt project files, portable-name unit cases.
- Mutation checks: 23 of 25 seeded faults make a test fail. The two that do not are redundant layers: the `..` segment check (the trailing-dot rule also catches it) and the early version check (repeated under the store lock). An earlier survivor, a failed update left half-applied in memory, led to a new assertion; a race between restore and snapshot delete was removed by reading the snapshot under the store lock.
- The real gateway binary on loopback with the example from the feature page, plus a viewer key: commit, snapshot, member added, rename with `copy_from`, a stale commit (409), a `nul.tar.gz` path (400), viewer download (bytes match), viewer commit (403), snapshot export (ZIP digest matched, `sha256sum -c SHA256SUMS` passed, entry `src/main.go`), restore, outsider (404); project files 0600 in 0700 directories; the gateway restarted on the saved project files.

## 2026-11-08 - Scripted backup and restore of the stack's volumes

### Added
- `scripts/backup.py` with `list`, `backup`, `verify` and `restore` ([commands/backup.md](commands/backup.md)). One `.tar.gz` per Docker volume (by default every volume of the Compose project except the Ollama model caches), plus `manifest.json` and `SHA256SUMS`, in a new owner-only directory. Restore verifies checksums, manifest and every archive member first, keeps numeric owners and modes (including the volume root), refuses volumes in use and non-empty volumes without `--force`, and creates missing volumes with Compose labels. The volumes are read and written by a short-lived, digest-pinned Python helper container with no network, a read-only root and only the capability each step needs; archives stream through it, so no host tool other than Python and Docker is needed (Windows included).
- `scripts/test_backup.py` (10 unit tests: pack/unpack round trip, `--clear`, eight hostile archive members rejected by the host check, the helper's own extraction filter refusing `..`, tampered archive, manifest path injection, bad names, locked-down helper command).

### Changed
- DEPLOYMENT.md production checklist item 8 and [production-readiness.md](production-readiness.md) point to the script.

### Verification
- Docker Desktop on the maintainer's Windows 11 PC, `deploy/compose.yml` (gateway + Python node + mock Ollama, project `p2p-ai-baktest`): smoke passed; backup refused while the stack ran; backup after `stop` (3 volumes); verify; `down --volumes`; restore into fresh volumes; every file's owner (10001), mode (0700 dirs, 0600 keys, root 0700) and SHA-256 identical before and after; restore refused on non-empty volumes; `--force` restore; stack up again and smoke passed with the same gateway public key; verify of a copy with one changed byte failed (checksum mismatch); backup directory ACL was owner-only. Unit tests 10/10 in the sandbox (Linux); on Windows 9/10 before the mode check was limited to POSIX hosts.

## 2026-11-08 - Signed releases: release.py and the manual release procedure

### Added
- `scripts/release.py` with `keygen`, `build`, `package`, `scan`, `publish`, `sign` and `verify` ([commands/release.md](commands/release.md)). A release is `dist/<version>/`: each image as a `docker save` tarball, an SPDX 2.3 and a CycloneDX SBOM per image (syft), the trivy report per image, the source archive (`git archive`), `images.txt`, and a cosign-signed `SHA256SUMS` over all of it. `publish` pushes the images, signs each registry digest and attaches the SPDX SBOM as a signed attestation. cosign v3.1.3, syft v1.55.0 and trivy 0.76.1 run as digest-pinned containers, so the host needs only Python, git and Docker (Windows included).
- `scripts/test_release.py` (9 unit tests: version, prefix and SHA256SUMS validation including traversal attempts, key directory inside the repository refused, weak passphrase refused, tool containers offline and hardened, passphrase never on a command line).
- [features/release-process.md](features/release-process.md): the manual test gates (static/unit, gitleaks, dependency audits, Docker gates for all five node languages, hardening `--running`) and the release steps, for while GitHub Actions minutes are used up.

### Verification
- Docker Desktop on the maintainer's Windows 11 PC, local unpushed tag `v0.0.0-rc.1`, images `gateway` and `ingress`: build refused without the tag; keygen; keygen refused to overwrite; build; package (2 tarballs, 4 SBOMs, source archive); scan (0 findings in both); sign; verify PASS on all 8 files; verify with a different key fails (invalid signature); verify after changing one byte of `images.txt` fails on that file; verify after restoring it passes. `scripts/test_release.py` 9/9 on the PC and in the sandbox.
- Not run: `publish` and `verify --images` (no registry account used in testing).

## 2026-11-08 - Resource limits and a hardening check for every Compose service

### Added
- `scripts/compose-hardening-check.py` and its unit tests: checks every service of a Compose file for `cap_drop: [ALL]`, `no-new-privileges`, no unconfined seccomp/AppArmor/SELinux option, not privileged, no host namespaces or Docker socket, a read-only root filesystem, memory and pids limits and loopback-only ports. `--running PROJECT` checks the running containers and reads `Seccomp: 2` and `NoNewPrivs: 1` from `/proc/1/status` in each. Documented in [commands/compose-hardening-check.md](commands/compose-hardening-check.md).
- `P2P_OLLAMA_MEM_GB` (default 8) in the root `docker-compose.yml` and `deploy/peer-node/compose.yml` (and `.env.example`).

### Changed
- Every service in `docker-compose.yml` (including the optional `postgres`), `deploy/compose.yml`, `deploy/peer-node/compose.yml` and `deploy/gateway/compose.yml` has `mem_limit`, `memswap_limit` and `pids_limit`, and a `cpus` limit where a fixed value is safe (table in [configuration/docker-compose.md](configuration/docker-compose.md); the public gateway in [configuration/gateway-compose.md](configuration/gateway-compose.md)). CI checks all of them, including the peer-node GPU and TLS-test overlays.
- The node services report `P2P_NODE_RAM_GB` = the Ollama limit by default in the real-Ollama stacks, and 4 in `deploy/compose.yml` (mock Ollama), because their own container is now limited to 512 MiB: reporting that limit made the gateway answer 503 `no_capacity` for a 1b model.
- The legacy `ollama` and `ollama-model-init` services, `p2p-runtime-tests` and `redis` got `cap_drop: [ALL]` and `no-new-privileges`; `ollama`, `ollama-model-init` and `redis` also a read-only root filesystem. `redis` runs as the image's `redis` user.

### Verification
- `docker compose config` and the checker on every file and profile: root file with all profiles 166/0, `deploy/compose.yml` 56/0, peer-node 42/0 (also with the GPU and TLS-test overlays), `deploy/gateway/compose.yml` 13/0 with `--allow-public-ports`. Unit tests 13/13.
- Docker on the maintainer's Windows 11 / Docker Desktop 29.9.2: `scripts/p2p.py docker-p2p --model llama3.2:1b` passed for all five node languages with `--running` on each live stack (`Seccomp: 2` and `NoNewPrivs: 1` in every container). `deploy/compose.yml` with `--running` and `smoke.py` passed for all five node languages with approval off and on (10/10). The first run of that stack failed with 503 `no_capacity` for every image because the node reported its 512 MiB limit as RAM, which is why the stack now sets `P2P_NODE_RAM_GB`.
- After the rebase onto `main` (b3722e8): static checks, the python deploy stack with approval off and on, and the optional `postgres` (healthy, `--running` 7/0, 512 MiB / 256 pids / 2 CPUs, seccomp active).

## 2026-11-08 - Legacy worker policy gate removed

### Removed
- `p2p-ai-model-network/worker/` (Go policy gate, 123 lines plus tests). Every rule it had is in `P2P-AI-Nodes/Go/internal/node/policy.go` and in the shared policy vectors (`P2P-AI-Nodes/spec/vectors.json`, 31 cases) that all five node languages test. The vectors cover each legacy test case (unknown op such as `EXEC_SHELL`, model by name, digest not allow-listed, model cap, not loaded, context too large or negative, overheating, untrusted gateway, disabled) plus the hard 2-model cap, CPU load and contribution modes. Nothing in the repository imported the module.

### Changed
- CI: the module is out of the Go matrix and the `govulncheck` loop. `scripts/test-all.sh` and `.ps1` have no "Worker Go" step.
- Docs: `BUILD.md`, `CONTRIBUTING.md`, [architecture.md](architecture.md) (the component row now points at the node policy), [production-readiness.md](production-readiness.md), [INTEGRATION_AUDIT_PREVIOUS_WORK.md](INTEGRATION_AUDIT_PREVIOUS_WORK.md), the legacy folder's BUILD, README, TODO and memory pages, and [MASTER-TODO.md](MASTER-TODO.md) section 13 (Project B leftovers ticked).

## 2026-11-08 - Trust levels in the TypeScript and Rust gateways

### Added
- Trust levels `private` > `trusted` > `public` ([features/gateway-trust-levels.md](features/gateway-trust-levels.md), design in [public-network.md](public-network.md) section 2), in `P2P-AI-Gateways/TypeScript` and `P2P-AI-Gateways/Rust`:
  - settings `GATEWAY_NODE_TRUST` (`trusted` or `public`, default `trusted`) and `GATEWAY_DEFAULT_MIN_TRUST` (default `trusted`);
  - the static `GATEWAY_OLLAMA_URL` node is `private`; enrolled nodes get `GATEWAY_NODE_TRUST`; a `trust` field sent by a node is ignored;
  - `POST /v1/admin/nodes/{id}/trust` (admin) sets one node's level and logs the change;
  - key field `min_trust` on `POST /v1/admin/keys`, shown in the key list and kept in the state file;
  - request header `X-P2P-Trust`, which can only raise the key's level;
  - every routing stage (climb order, tiered drafts, failover, distributed cluster) uses only nodes at or above the required level; otherwise 503 `no_eligible_node`, never a fallback;
  - `trust` on jobs and on nodes in `GET /v1/status`; model lists show only models the key may use.
- Tests: 8 TypeScript tests and 7 Rust tests named `trust`.

### Changed
- [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md): new section 9 (trust levels). The stale second `METRICS_TOKEN` row ("Go gateway only") is removed.
- [public-network.md](public-network.md) (status, sections 2.2, 2.5, 9 and 12), [MASTER-TODO.md](MASTER-TODO.md) section 12, the TypeScript and Rust gateway READMEs and [features/gateway-metrics.md](features/gateway-metrics.md) (error code list).

## 2026-11-08 - control.proto compiles, lints and has a breaking-change check

### Added
- `p2p-ai-model-network/protocol/buf.yaml`: STANDARD lint rules with two naming exceptions, and FILE breaking-change rules ([configuration/protocol-buf-yaml.md](configuration/protocol-buf-yaml.md)).
- `p2p-ai-model-network/protocol/package.json` and `package-lock.json`: the buf CLI 1.74.0, pinned exactly with integrity hashes, and the scripts `build`, `lint` and `breaking` ([commands/proto-lint.md](commands/proto-lint.md)).
- CI job `protocol`: `npm ci --ignore-scripts`, `npm run lint`, and `npm run breaking` on pull requests. `scripts/lint-all.sh` and `.ps1` run the lint too. Dependabot proposes buf updates monthly.

### Changed
- `control.proto`: the gRPC service is renamed from `Gateway` to `GatewayService` (buf rule SERVICE_SUFFIX). Nothing implements the service yet; message names, field numbers and JSON names are unchanged. Its status comment now says it compiles and lints. That rename is the only difference `buf breaking` reports against the old `main`.
- `p2p-ai-model-network/BUILD.md`, its README and TODO, [api-reference.md](api-reference.md) and [MASTER-TODO.md](MASTER-TODO.md) section 13 updated.

### Verification
- `npm run lint`: clean (exit 0). With the two exceptions removed, buf reports exactly those two rules plus nothing else (exit 100). `buf breaking` against `origin/main` reports only the service rename. `npm audit`: 0 vulnerabilities (2026-11-08).

## 2026-11-08 - Manual tests for peer-node setup recorded as pending

### Changed
- [MASTER-TODO.md](MASTER-TODO.md) section 1: the two-host TLS test (stages 2 and 3), the TLS test with Dockerfile-built images and the full Windows `setup.ps1` start are marked "pending, the maintainer runs it manually", each with a link to the steps and to where the result is recorded. [testing/two-host-tls-test-plan.md](testing/two-host-tls-test-plan.md) and [commands/peer-node-tls-test.md](commands/peer-node-tls-test.md) say the same.

## 2026-11-08 - Public network design and policy templates

### Added
- [public-network.md](public-network.md): design for letting strangers run nodes (MASTER-TODO section 12, roadmap M8). It covers trust levels `private`, `trusted` and `public`. A node's level is set only by the operator, and each key and request sets a minimum level. The level is checked on every stage, with no fallback, so sensitive prompts never reach public nodes. It also covers known-answer and duplicate checks for bad output, digest checks, reputation and quarantine, Sybil defences, a contribution ledger, and what is not promised. Not built yet; the gateway work is next.
- [policies/](policies/README.md): templates for an acceptable use policy, contributor terms (consent) and incident response. They have placeholders for contacts and retention periods and need review before an operator publishes them.

### Changed
- [security-model.md](security-model.md): the "known vulnerabilities" list described the October code (unsigned web session cookie, fail-open web rate limits, Go gateway without auth or TLS). All three are fixed, checked against the code. The prompt-privacy row now links the design.
- [MASTER-TODO.md](MASTER-TODO.md) section 12: four items marked partly done (designed or drafted), with links. [architecture.md](architecture.md) and the runtime's THREAT-MODEL link the design from their trust profile tables. Docs index updated.

## 2026-11-08 - One-command peer-node setup, public gateway Compose file, optional PostgreSQL

### Added
- `deploy/peer-node/setup.sh` (Linux, macOS) and `deploy/peer-node/setup.ps1` (Windows, PowerShell 5.1 and 7): one command turns the gateway operator's address, gateway id, public key and enrollment token into a running peer node. They check Docker, validate every value with the entrypoint's allow-lists, take the token only from a file, stdin or a hidden prompt (never an argument), check the key and id against the live gateway's `GET /v1/node/identity` over verified https (optional certificate pin), write `.env`, `gateway/` and `secrets/` with safe permissions, download the model and start the node. Options for a GPU (`--nvidia`, `--gpus`), private CA, published image and automation (`-y`, `--token-stdin`). Documented in [commands/peer-node-setup.md](commands/peer-node-setup.md).
- `deploy/peer-node/compose.gpu.yml`: optional override that gives Ollama the NVIDIA GPU (replaces the commented-out block in `compose.yml`).
- `deploy/gateway/compose.yml` and `.env.example`: the public gateway that peer nodes on other machines attach to. Go gateway only, TLS on the API and the node port (no `GATEWAY_ALLOW_INSECURE_HTTP`), node approval on by default with an approvals file, node port published, API on loopback by default, JSON logs and the access log on (`GATEWAY_LOG_FORMAT`, `GATEWAY_ACCESS_LOG` from #39), least-privilege container. Documented in [configuration/gateway-compose.md](configuration/gateway-compose.md).
- `scripts/peer-node-tls-test.sh` and `deploy/peer-node/compose.tls-test.yml` (test only): runs the public gateway file and an installer-built peer node as two separate Compose projects on one Linux host, over TLS with a test CA and pin, then `deploy/smoke.py` over https with approval on. Documented in [commands/peer-node-tls-test.md](commands/peer-node-tls-test.md).
- Optional PostgreSQL in the root `docker-compose.yml`, profile `postgres`, off by default: digest-pinned `postgres:18.6-alpine`, runs as UID 70 with no capabilities and a read-only root, password from a Compose secret file, SCRAM-SHA-256 for every login, alone on an internal `database` network with no host port. `python deploy/generate_env.py --postgres` creates the secret. Nothing connects to it yet.
- Docs: [DECISIONS.md](DECISIONS.md) ADR-017 (NodeBridge: retire from deployments, port, or keep), [features/gateway-replicas.md](features/gateway-replicas.md) (design for several gateway replicas with attached nodes), [testing/two-host-tls-test-plan.md](testing/two-host-tls-test-plan.md).

### Changed
- `docs/configuration/peer-node-compose.md`, DEPLOYMENT.md ("Run a peer node" now one command; new "Run a public gateway"), README.md, `deploy/README.md`, [configuration/docker-compose.md](configuration/docker-compose.md) (PostgreSQL profile), the NodeBridge README (links the ADR), the docs index and [MASTER-TODO.md](MASTER-TODO.md) section 1.
- `deploy/generate_env.py` takes `--postgres`.
- `.gitignore`: `deploy/gateway/tls/` and `/.secrets/`.

### Fixed
- The peer-node docs told suppliers to `chmod 600 secrets/enroll_token`. Compose bind-mounts that file into the node container, which runs as UID 10001, so on Linux the node could not read it and exited (`P2P_NODE_ENROLL_TOKEN_FILE is unreadable`). Reproduced with a Compose secret and a UID 10001 container. The folder is now 0700 and the file 0644 (the installers do this; Windows uses a user-only ACL). Docker Desktop was not affected, which is why the Windows runs passed.

### Verification
- `shellcheck` 0.11.0 clean for both new shell scripts.
- `scripts/peer-node-tls-test.sh --no-build` on Linux Docker Engine 29.9.2 (cloud test container): **ALL PASS**, 13 checks plus `deploy/smoke.py` 16/16 over https with approval on. The gateway and Go node binaries were built from this commit and copied onto the Dockerfiles' pinned `alpine:3.24` base with the real entrypoint, because image builds could not download packages there; a run with the Dockerfile-built images is still to do.
- The Go gateway with `GATEWAY_TLS_CERT`/`KEY` serves TLS 1.2 and 1.3 and refuses TLS 1.1 on both ports (`openssl s_client`).
- `setup.ps1` on the maintainer's Windows 11, Windows PowerShell 5.1 and PowerShell 7: 15/15 checks each against an https stand-in with a test CA (refusals, valid run, file encoding, ACL, `docker compose config` on the written `.env`). No containers were started in that run.
- PostgreSQL profile on Linux Docker Engine: healthy, `uid=70`, read-only root, `CapDrop [ALL]`, no published port; logins without a password or with a wrong one refused, with the secret accepted. `docker compose config -q` passes with and without the profile (the secret file is needed only when the profile runs).

## 2026-11-08 - Go gateway: artifact registry and ZIP exports

### Added
- Artifact routes: `GET /v1/artifacts` (optional `?job_id=`), `GET /v1/artifacts/{id}`, `GET/HEAD /v1/artifacts/{id}/download` (Range, ETag), `DELETE /v1/artifacts/{id}`, and `GET /v1/jobs/{job_id}/files`. Artifacts are store records with `source` `generated` (job output, with `job_id`, `peer_id`, `model_id`) or `export`. Documented in [features/artifacts-and-exports.md](features/artifacts-and-exports.md).
- `POST /v1/exports`: builds a ZIP from your own available files, with a `SHA256SUMS` manifest, unique entry names (case-insensitive), Windows device names prefixed, and every file re-hashed against its stored SHA-256. At most one export per key and two at a time per gateway.
- Gateway function `registerArtifact` for job outputs (type allow-list, size cap, quota, quarantine), for the node result path and the sandbox runner to call.
- File records can expire (`expires_at`); expired records are hidden at once and deleted by the minute sweep. Exports expire after `GATEWAY_EXPORT_TTL_SEC` (default 7 days). New `GATEWAY_EXPORT_MAX_FILES` (default 1000).
- File objects now include `source` (and `job_id`, `expires_at` when set).

### Verification
- `go vet ./...` and `go test -race ./...` pass, with 7 new tests in `artifacts_api_test.go` (ZIP contents and names, cross-key and non-artifact ids, refusals and limits, tampered stored file, quarantined input, capacity, registration and job listing, expiry and sweep, config). Mutation checks: removing the name de-duplication, the device-name prefix, the artifact-only check, the integrity check, the expiry check at read time or the export slot each makes a test fail (the slot mutation hangs the test).
- The real gateway binary on loopback with the example from the feature page: two uploads exported, ZIP digest matched the artifact's `sha256`, and `sha256sum -c SHA256SUMS` passed after unzipping.

## 2026-11-08 - Go gateway: resumable upload sessions, quarantine and Range downloads

### Added
- Go gateway upload sessions (`/v1/uploads`): create with name, size and SHA-256; upload fixed-size parts in any order with a SHA-256 header each (`PUT /v1/uploads/{id}/parts/{n}`); inspect (`GET`), complete (`POST .../complete`, idempotent) and abort (`DELETE`). Default limits: 1 GiB per file, 8 MiB parts, 24 h session lifetime, 10 GiB per key (stored plus pending), 20 GiB of pending uploads in total, 8 open sessions per key. New package `internal/uploads` (standard library only). Documented in [features/upload-sessions.md](features/upload-sessions.md).
- File-type allow-list for both upload routes: each allowed extension must match what content sniffing finds; HTML, SVG and XML are not accepted. `GATEWAY_UPLOAD_ALLOWED_EXTENSIONS` can narrow the list.
- Quarantine with optional ClamAV scanning (`GATEWAY_SCAN_CLAMD_ADDR`): files stay `quarantined` until clamd reports them clean; infected files become `rejected` and their bytes are deleted.
- File records report `state` and `scan_status`.
- Settings `GATEWAY_UPLOAD_DIR`, `GATEWAY_UPLOAD_MAX_FILE_BYTES`, `GATEWAY_UPLOAD_PART_BYTES`, `GATEWAY_UPLOAD_SESSION_TTL_SEC`, `GATEWAY_UPLOAD_OWNER_QUOTA_BYTES`, `GATEWAY_UPLOAD_STAGING_QUOTA_BYTES`, `GATEWAY_UPLOAD_MAX_OPEN_SESSIONS`, `GATEWAY_UPLOAD_ALLOWED_EXTENSIONS`, `GATEWAY_SCAN_CLAMD_ADDR`, all validated at start (also listed in `P2P-AI-Gateways/SPEC.md`).
- Design record for MASTER-TODO section 4 with the delivery order of the remaining slices (artifacts and ZIP export, projects and snapshots, signed workspace commands, agent runs, the Node.js MCP host, the remote MCP endpoint, extraction and retention): [features/files-workspaces-agents-mcp-design.md](features/files-workspaces-agents-mcp-design.md).

### Changed
- `GET /v1/files/{id}/content` now also answers `HEAD` and supports `Range`, `If-Range`, `If-None-Match` and `If-Modified-Since` (the ETag is the file's SHA-256), and sends `Content-Security-Policy: default-src 'none'; sandbox`.
- `POST /v1/files` checks the file type (415 when not allowed) and counts against the per-key upload quota.
- Metrics and access-log route class `files` for `/v1/files*` and `/v1/uploads*` (was `other`); [features/gateway-metrics.md](features/gateway-metrics.md) updated.
- A quarantined or rejected file is refused for download and in chat `attachments` with 409 `attachment_not_ready`.
- Docs: [GO_FILE_AGENT_HERMES_API.md](GO_FILE_AGENT_HERMES_API.md) section 16, [MASTER-TODO.md](MASTER-TODO.md) section 4, [features/file-attachments-and-agentic-workspaces.md](features/file-attachments-and-agentic-workspaces.md) and the docs index.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass, including 11 new manager, policy and clamd tests and 6 new HTTP tests (cross-key access, wrong part sizes and digests, conflicting retries, disguised binaries and HTML, quotas, Range/HEAD/304/416, clean, infected and unreachable scanner, chat with a rejected file, config validation).
- The real gateway binary on loopback with the curl example from the feature page: a 3.3 MiB PDF in four 1 MiB parts, completed, then downloaded in two pieces with `Range` / `curl -C -`; the SHA-256 matched and the files were 0600 in 0700 directories.

## 2026-11-08 - Node Manager: tray icon, start/stop, settings, enrollment token, node log

### Added
- Node Manager (`P2P-AI-Nodes/Python/p2pmanager`) can now run the node, not only watch it:
  - **Start / Stop node** buttons. By default it runs the bundled Python node; `--node-exe PATH` runs a node of another language; `--no-node-control` keeps it view-only. `--start-node` starts the node with the manager.
  - **Node log**: the node's output (last 2000 lines) in the dashboard.
  - **Change settings**: a form for 16 safe settings (gateway URL, id and key, Ollama URL, mode, models, limits). It creates `node.json` on first run, keeps every other key, and is checked by the node's own validator before it is written.
  - **Gateway enrollment token**: pasted once, saved to an owner-only `enroll.token` next to the config, never shown again.
  - **Tray icon** (`--tray`): coloured status dot with Open dashboard, Start node, Stop node and Quit (Quit also stops the node it started). Optional packages pinned with hashes in `P2P-AI-Nodes/Python/requirements-gui.txt`.
  - `run-node` subcommand, so one packaged executable can be both manager and node (for the installer).
- [files/requirements-gui.md](files/requirements-gui.md): the tray dependency file, every entry, licences and update steps.
- `P2P-AI-Nodes/Python/tests/test_manager_control.py`: 49 tests.

### Changed
- [features/node-manager.md](features/node-manager.md) and [commands/p2pmanager.md](commands/p2pmanager.md) cover the new features, options and routes; `POST` is now accepted (only with the checks below), other write methods still get 405.
- [MASTER-TODO.md](MASTER-TODO.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) R-066, [gui-roadmap.md](gui-roadmap.md), `P2P-AI-Nodes/docs/GUI-PLAN.md`: tray app and control done; installers next.
- `.gitignore`: `enroll.token` and `*.token`, so a token the manager saves inside a checkout is never committed.

### Verification
- `python -m pytest tests` in `P2P-AI-Nodes/Python`: 162 passed, 1 skipped. `bandit -q -r p2pmanager`: no findings (two reviewed false positives marked `nosec` with the reason). `pyflakes`: clean.
- Browser run (Chromium via Playwright) with a real Python node, mock gateway and mock Ollama, starting from no `node.json`: an incomplete save was refused with the node's message; a complete save created the file; a short token was refused and the field cleared; a good token was saved (file 0600, not in the page); Start brought the node Online with its log visible; a save while running said to restart; Stop showed "Stopped (last exit code 0)"; 390 px width without horizontal scroll.
- Tray: start, stop, open link and Quit (which stopped the node) driven headless with pystray's Xorg backend under Xvfb. The icon itself was not drawn (no tray host there); to be checked on Windows with the installer.
- `pip-audit 2.10.1` (PyPI advisory data) on pystray 0.19.5, Pillow 13.0.0, six 1.17.0, python-xlib 0.33: no known vulnerabilities. `pip install --require-hashes -r requirements-gui.txt` succeeds in a fresh virtual environment.

## 2026-11-08 - Node Manager: local status dashboard for every node

### Added
- `P2P-AI-Nodes/Python/p2pmanager`: a read-only dashboard for a running node of any language. `python -m p2pmanager --config node.json` serves a page on `127.0.0.1:8095` showing whether the node runs and is registered, its peer id, mode, loaded models, hardware, job counters and the `node.json` settings (key and token files by path only). It reads only the node's loopback `/healthz` and `/status` (NODE-SPEC section 9). Standard library only. Documented in [features/node-manager.md](features/node-manager.md) and [commands/p2pmanager.md](commands/p2pmanager.md).
- `P2P-AI-Nodes/Python/tests/test_manager.py`: 39 tests, including non-loopback addresses, redirects, oversized and hostile status bodies, DNS rebinding, token reuse and expiry, path traversal, refused methods, and checks that key and token contents never appear in any response.

### Changed
- [gui-roadmap.md](gui-roadmap.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) R-066, [MASTER-TODO.md](MASTER-TODO.md) section 5, `P2P-AI-Nodes/docs/GUI-PLAN.md`, `P2P-AI-Nodes/README.md` and `P2P-AI-Nodes/Python/README.md`: the dashboard is done; the tray app, start/stop, config editor and installers are next.

### Verification
- `python -m pytest tests` in `P2P-AI-Nodes/Python`: 113 passed, 1 skipped (the real-Ollama test). `bandit -r p2pmanager` and `pyflakes`: no findings.
- Browser check per node language: Python, Go and TypeScript nodes show Online with every field; the Rust node shows "Running (registration not reported)" because its `/status` sends only peer id, mode and version (node gap, not fixed here). C++ not run (build downloads blocked in the cloud environment).
- Browser check (Chromium via Playwright): a real Python node against the mock gateway and mock Ollama, then the manager. The page showed Online, the peer id, hardware and config, no console errors, in light and dark mode and at 390 px width without horizontal scroll. A reused sign-in link got 403. After stopping the node the page showed "Node not running" within one poll and cleared the node fields.

## 2026-11-08 - Legacy gateway removed; one copy of the architecture decisions

### Removed
- `p2p-ai-model-network/gateway/` (legacy Go gateway: scheduler, cluster scheduler, compression config, Ollama facade, unpinned Dockerfile). It never compiled, was excluded from `test-all` and CI, and is replaced by `P2P-AI-Gateways/`. The code is in git history at `d3d57a6`. Its feature page `p2p-ai-model-network/docs/features/ollama-integration.md` is removed with it.
- `distributed-ai-model-network/docs/DECISIONS.md`, `p2p-ai-model-network/docs/DECISIONS.md` and `p2p-ai-model-network/docs/ROADMAP.md` (the ROADMAP was identical to the one kept in `distributed-ai-model-network/docs/`).

### Added
- [DECISIONS.md](DECISIONS.md): one list of architecture decisions for the whole repository. The two old copies agreed on ADR-001 to ADR-010 but gave ADR-011 to ADR-013 different meanings; a table at the top shows how they were merged. ADR-013 is updated with what exists today (Ed25519 verifier, mTLS transport, the stage worker's mandatory trust file). ADR-015 (compression is optional) was cited in `compression.hpp` but never written down; it is now. The old Project B ADR-013 is ADR-016.

### Changed
- Every doc, script and CI comment that pointed at the removed files: `README.md` (status line, ADR list, handoff order), `CONTRIBUTING.md`, `AI_INSTRUCTIONS.md`, `BUILD.md`, `DEPLOYMENT.md`, `NEXT_TODO.md`, `setup-p2p-network.sh` (its "start the gateway" hint now uses `P2P-AI-Gateways/Go`), `docker-compose.yml` and `.github/workflows/ci-cd.yml` (comments only), `scripts/test-all.sh` and `.ps1` (comments only), [architecture.md](architecture.md) (the Project B component table now lists the real gateway files), [features/compression.md](features/compression.md) (describes the gzip the gateways really do), [production-readiness.md](production-readiness.md) (also: all four gateways publish metrics now), [SECURITY.md](SECURITY.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) (R-063), [INTEGRATION_AUDIT_PREVIOUS_WORK.md](INTEGRATION_AUDIT_PREVIOUS_WORK.md), [features/ci-security-scanning.md](features/ci-security-scanning.md), `P2P-AI-Gateways/README.md`, and both legacy folders' README, docs index, TODO and memory pages. `p2p-ai-model-network/BUILD.md` is rewritten for what that folder still holds (web app, worker policy gate, draft `control.proto`, peer agent).
- [tutorials.md](tutorials.md): Tutorial 1 (first gateway and first request) now uses `P2P-AI-Gateways/Go`; Tutorial 3 is now "Add an API Route to the Gateways"; Tutorial 7 is now "Configure Tiers and Apex Routing" with the real `GATEWAY_*` settings. All three used the removed gateway.
- [MASTER-TODO.md](MASTER-TODO.md) section 13: legacy gateway removal and the single DECISIONS/ROADMAP copy ticked; the worker and `control.proto` leftovers marked partly done with the reason they stay; the folder move left open until the web app work has merged.

### Fixed
- `scripts/*.sh` and `setup-p2p-network.sh` are now executable in git (they were mode 644), so `scripts/test-all.sh` runs as written in `BUILD.md` instead of failing with "Permission denied". The CI jobs that call `scripts/ci-install-scanners.sh` directly (trivy, gitleaks) needed this too; CI has not run since the Actions minutes ran out, so that failure was never seen.

### Verification
- See [SECURITY-LOG.md](SECURITY-LOG.md), entry "Legacy gateway removed".

## 2026-11-08 - Prometheus metrics in the Python, TypeScript and Rust gateways

### Added
- `GET /metrics` in the Python, TypeScript and Rust gateways, the same as the Go gateway: same metric names, labels, buckets, token rules and 404 when `GATEWAY_METRICS_TOKEN` is empty. One dashboard now works for all four. `go_goroutines` stays Go only; `p2p_gateway_shared_state_enabled` is always 0 outside Go (no Redis). New files `p2p_gateway/metrics.py`, `src/metrics.ts`, `src/metrics.rs`; no new dependencies.

### Changed
- [features/gateway-metrics.md](features/gateway-metrics.md), `P2P-AI-Gateways/SPEC.md` (the `METRICS_TOKEN` row and a new `GET /metrics` endpoint row), `P2P-AI-Gateways/.env.example`, the Python, TypeScript and Rust READMEs, the docs index and [MASTER-TODO.md](MASTER-TODO.md) section 3.

### Fixed
- Rust gateway: `cargo clippy --all-targets -- -D warnings` is clean again with Rust 1.97 (10 style findings in older code, no behaviour change), so `scripts/lint-all.sh` no longer stops at the Rust step.

### Verification
- Python 35 passed / 1 skipped, TypeScript 24/24, Rust 21/21 e2e plus 3 unit tests, `cargo clippy -D warnings` clean, `cargo fmt --check` clean (cloud Linux container, 2026-11-08). Rust tests also pass with Rust 1.88, the Docker image's version. Details and mutation checks in [SECURITY-LOG.md](SECURITY-LOG.md).

## 2026-11-08 - To-do list split into work streams; four more out-of-date docs fixed

### Changed
- [MASTER-TODO.md](MASTER-TODO.md): new "Who is working on what" table that gives every section one work stream; platform phase 1 ticked (done in section 1); section 14 items for `BUILD.md`, `architecture.md`, `network-api.md`, the legacy security log and the traceability header ticked.
- `BUILD.md` rewritten for the current layout. It described the October 2026 "Project A / B" tree, a Go gateway that no longer compiles and a web app that was not yet in the repository.
- [architecture.md](architecture.md): the v0.1.0 "Included / Not included (TODO)" lists replaced with what `main` has today.
- [network-api.md](network-api.md): HTTP 429 described as implemented (rate, quota, concurrency and lockout limits, `Retry-After`), not "future".

### Fixed
- `p2p-ai-model-network/docs/SECURITY-LOG.md`: the zod 3 accepted risk (GHSA-mrhx-c7xc-m3w5) is recorded as closed; the web app already uses zod 4.6.7.

## 2026-11-08 - Web app: two-factor authentication, Argon2id passwords, node:sqlite decision

### Added
- Two-factor authentication for web accounts: TOTP authenticator apps (RFC 6238, `web/src/lib/totp.ts`) plus ten single-use recovery codes (`web/src/lib/mfa.ts`). With MFA on, `POST /api/auth/login` returns `{mfaRequired, challenge}` and no session, and `POST /api/auth/mfa/verify` completes sign-in. New routes `GET /api/auth/mfa` and `POST /api/auth/mfa/{setup,enable,disable,recovery-codes}`. Admins can reset another user's MFA (`PATCH /api/users/{id}` `{resetMfa: true}`). `MFA_REQUIRE_ADMIN=true` makes admin APIs refuse admins without MFA. `MFA_TOTP_ALGORITHM` (`SHA1` default, `SHA256`). New **Security** page, a sign-in code step, and a 2FA badge and **Reset 2FA** on *Users & caps*. Documented in [features/mfa.md](features/mfa.md).
- Argon2id password hashing (`crypto.argon2Sync`, Node >= 24.7) with the OWASP minimum parameters; scrypt (N=2^15, r=8, p=3) as the fallback on older Node; PBKDF2-HMAC-SHA256 (600 000 iterations) with `PASSWORD_HASH=pbkdf2` for FIPS systems. Old hashes are verified and upgraded at the next successful sign-in. Evaluation in [features/password-hashing.md](features/password-hashing.md).
- ADR-018 ([DECISIONS.md](DECISIONS.md)): keep `node:sqlite`, recorded as an accepted risk.
- Tables `user_mfa`, `mfa_recovery_codes`, `mfa_challenges` (created on start).
- Tests: `tests/unit/mfa.test.ts` (12 cases, RFC test vectors included), password-migration cases in `security.test.ts`, and a browser test that enrolls on the Security page and signs in with a recovery code.

### Changed
- CI `web` job runs on Node 26, the runtime image's major version. `scripts/test-all` keeps Node 22, which exercises the scrypt fallback.
- `GET /api/auth/me` includes `mfa: {enabled, required}`; `GET /api/users` includes `mfa`.
- `playwright.config.ts` gives the test server a random throwaway `WEB_DATA_KEY`.
- Docs: [configuration/web-env.md](configuration/web-env.md) (`MFA_REQUIRE_ADMIN`, `MFA_TOTP_ALGORITHM`, `PASSWORD_HASH`), the DEPLOYMENT.md production checklist (new item 7, MFA for admins), `WEB_PLATFORM.md`, [MASTER-TODO.md](MASTER-TODO.md) section 7 (two items ticked) and the docs index.

### Fixed
- (In #50) `secretbox.ts` read `WEB_DATA_KEY_FILE` through a dynamic path, which made Turbopack trace the whole project into the standalone output. The call is now marked `turbopackIgnore`, and the standalone output holds only `server.js`, `.next` and `node_modules` again.

### Verification
- `vitest` 79/79 on Node 26.13.0 (argon2id) and on Node 22.23 (scrypt fallback). `tsc`, `eslint` and `next build` pass. Playwright 15/15 against the production build on Node 26.
- Mutation checks (each made a test fail): no replay guard, no login challenge, a reusable challenge, reusable recovery codes, MFA changes allowed with an API key, no admin policy, no password re-check on disable, and other sessions not signed out on enable.

## 2026-11-08 - Web app: per-user gateway keys

### Added
- Per-user gateway keys (`web/src/lib/gateway-credentials.ts`): in gateway mode each web user chats with their own gateway key, issued through `POST /v1/admin/keys` (role `user`, the user's monthly cap) on their first chat, rotated when their cap changes, replaced once when the gateway rejects it, and deleted on the gateway when the user is disabled (queued by a database trigger and retried). `GATEWAY_PER_USER_KEYS` (`auto` default, `true`, `false`). Documented in [features/per-user-gateway-keys.md](features/per-user-gateway-keys.md).
- Encryption at rest for stored secrets (`web/src/lib/secretbox.ts`): AES-256-GCM with a random IV, bound to the row, with a key fingerprint. Key from `WEB_DATA_KEY` or `WEB_DATA_KEY_FILE`.
- Tables `gateway_credentials` and `gateway_key_revocations`, trigger `gateway_credentials_revoke` (created on start; existing databases get them automatically).
- `GET /api/users` shows each user's gateway key id (`gatewayKey`), never the secret.
- [configuration/web-env.md](configuration/web-env.md): every web app environment variable with its default, allowed values and security impact.
- Tests: `tests/unit/gateway-credentials.test.ts` (13 cases against an in-process fake gateway).

### Changed
- Root `docker-compose.yml` `web` passes `GATEWAY_PER_USER_KEYS` (`WEB_GATEWAY_PER_USER_KEYS`, default `auto`) and `WEB_DATA_KEY`. Without `WEB_DATA_KEY` nothing changes (shared key, as before), so `scripts/compose-smoke.py` and `scripts/p2p.py docker-p2p` behave as before.
- Job statistics after a gateway chat are read with the key that ran the job (the gateway shows a job only to its owner). Read-only calls use the admin key when no service key is set.
- DEPLOYMENT.md production checklist: new item 6 (per-user gateway keys), data-key backup note, web read-only root filesystem, monitoring of `/api/health/inference`.
- Docs: [configuration/docker-compose.md](configuration/docker-compose.md), `web/.env.example`, [MASTER-TODO.md](MASTER-TODO.md) section 7, docs index.

### Verification
- `npx vitest run` 64/64, `tsc --noEmit`, `eslint .`, `next build`, Playwright 14/14.
- Mutation checks: using the shared key in per-user mode, not deleting the row on disable, not rotating on a cap change, issuing `admin` keys, not dropping a rejected key, and removing the burst de-duplication each make a test fail.
- Against the real Go gateway binary (built from this tree) and the production web build: two users each got their own `web-user-<id>` key with role `user` and the 200000 default cap. The gateway authenticated each key (it answered 503 "no capacity", since no node was attached, rather than 401). Disabling one user removed its key from `GET /v1/admin/keys`, and the audit log showed `gateway_key_issued`, `gateway_key_revoked` and `gateway_key_deleted`. After a gateway restart with no state file, the next chat re-issued the key by itself.

## 2026-11-08 - Web app: nonce CSP, read-only container, separate inference health

### Added
- Web app per-request CSP nonces: `src/proxy.ts` (Next.js 16 proxy) gives every page request a fresh 128-bit nonce; `src/lib/csp.ts` builds the policies. Production pages allow only scripts and `<style>` blocks with that nonce (`'strict-dynamic'`), with no `'unsafe-inline'` or `'unsafe-eval'` for scripts. API routes and build assets get `default-src 'none'`. Documented in [features/content-security-policy.md](features/content-security-policy.md).
- `GET /api/health/inference`: inference readiness (gateway mode: gateway, nodes, models; built-in mode: peers, models, engine). Verdicts only, cached 10 s, rate-limited, 503 unless every check is `ok`. Documented in [features/health-endpoints.md](features/health-endpoints.md).
- Tests: `tests/unit/csp.test.ts` (nonce format and uniqueness, no unsafe script sources, header-injection guard); e2e checks for a fresh nonce per request, a spoofed request nonce being overwritten, no CSP violations on the login page, an injected `onerror` handler being blocked, and the inference health body.

### Changed
- Root layout calls `connection()`, so every page renders per request (needed for nonces).
- `next.config.ts` no longer sets the page CSP; it keeps the shared headers and sets the deny-all CSP for `/api/*` and `/_next/static/*`.
- `GET /api/health` is web liveness only (process + SQLite), returns `component: "web"`, and returns 503 instead of 500 when the database throws.
- Root `docker-compose.yml` `web`: `read_only: true`, tmpfs for `/tmp` (64 MiB) and `/app/.next/cache` (256 MiB), both `noexec,nosuid,nodev`; the health check probes `/api/health` instead of `/`.
- `scripts/compose-hardening-check.py`: `web` removed from `READ_WRITE_ALLOWLIST`; the check now requires its read-only root filesystem ([commands/compose-hardening-check.md](commands/compose-hardening-check.md)).
- Docs: [configuration/docker-compose.md](configuration/docker-compose.md) (web table, the read-only `TODO(security)` closed), [MASTER-TODO.md](MASTER-TODO.md) section 7 (three items ticked), `p2p-ai-model-network/docs/WEB_PLATFORM.md`, docs index.

### Verification
- `npx vitest run` 51/51, `npx tsc --noEmit`, `npx eslint .`, `npm run build` pass. `npx playwright test` 14/14 against the production build, including the browser UI tests (login, chat with stage progress, admin pages) under the new policy.
- A headless Chromium walk over `/`, `/login` and all nine `/app` pages, including one chat, logged no CSP violation; an injected `<img onerror>` did not run and logged one.
- Standalone image run with `--read-only`, the two tmpfs mounts, `--cap-drop ALL` and `no-new-privileges`: login, every page and a chat work, writes to `/app` fail with "Read-only file system", `/data` is writable. With an unreachable `GATEWAY_URL`, `/api/health` stays 200 and `/api/health/inference` returns 503 `gateway: fail`.

## 2026-11-08 - Signed execution plans and structured logs in the Go gateway; out-of-date docs rewritten

### Added
- Go gateway: signing of execution plans for the distributed (layer-sharded) runtime. `GATEWAY_PLAN_KEY_FILE` turns it on with a dedicated Ed25519 key (created owner-only, must differ from the node-command key). `POST /v1/admin/plans` validates the model digest, layer count, stages, peers and lifetime, adds a random plan id, session id and nonce, signs, verifies its own signature, and returns the plan as JSON and as the exact bytes a head sends (`plan_b64`, `plan_sha256`). `GET /v1/admin/plans/key` returns the public key and a ready trust-file line for `p2p_stage_worker`. Off by default. Documented in [features/gateway-plan-signing.md](features/gateway-plan-signing.md) and `P2P-AI-Gateways/SPEC.md`. This is the plan-signing design the head-side driver was waiting for (REQUIREMENTS R-007, R-050); the driver itself is still to do.
- Shared test vector `distributed-ai-model-network/protocol/examples/plan-v1.txt` (one fixed plan signed with a public test-only seed). The Go test rebuilds it byte for byte; the C++ `test_runtime` decodes, verifies and authorizes it with the real Ed25519 verifier.
- Go gateway: structured logs. `GATEWAY_LOG_FORMAT=json` makes every log line one JSON object. `GATEWAY_ACCESS_LOG` (default `true`) writes one line per request with a gateway-generated request id (returned as `X-Request-Id` and sent to HTTP nodes), route class, status, duration, client IP, API key id, error code, and for inference the job id, model, node, tier and attempts. A client's own `X-Request-Id` is kept separately as `client_request_id` when it passes an allow-list. Documented in [features/gateway-structured-logs.md](features/gateway-structured-logs.md).
- Root `docker-compose.yml` passes `GATEWAY_LOG_FORMAT`, `GATEWAY_ACCESS_LOG` and `GATEWAY_PLAN_KEY_FILE` to the gateway.

### Changed
- The gateway's seed-file loader (node key and plan key) now opens the file first and checks the open handle (regular file, at most 256 bytes, no group or other access) instead of reading and then checking the path.
- A gateway panic is logged with its request id through the gateway logger instead of `fmt.Println`.
- Rewritten because they described an older state of the code: [build-matrix.md](build-matrix.md) (commands checked against each component's README, the gateway's writable-folder requirement for native runs), [tutorials-quickstart.md](tutorials-quickstart.md), Tutorial 6 in [tutorials.md](tutorials.md) (joining as a compute supplier with the peer-node files), and [commands.md](commands.md) (a table of the commands that exist today; the rest is marked as a planned design).
- Docs: `P2P-AI-Gateways/SPEC.md` (new variables and endpoints, `X-Request-Id`), DEPLOYMENT.md (logs, monitoring), [configuration/docker-compose.md](configuration/docker-compose.md), [files/stage-worker-files.md](files/stage-worker-files.md), [commands/p2p-stage-worker.md](commands/p2p-stage-worker.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) (R-050), [production-readiness.md](production-readiness.md), [MASTER-TODO.md](MASTER-TODO.md) (sections 2, 8, 10 and 14), the runtime's own TODO, CHANGELOG and docs index, and the docs index.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass. New tests: `logging_test.go` (3: ids, fields, no secrets or prompts in the log, off switch and config) and `plan_sign_test.go` (4: the shared vector and a pinned hash, 32 malformed or hostile requests refused, the endpoints and their auth, the audit line, key persistence, key separation by path and by value, key file mode and size checks).
- Mutation checks: dropping the client-id allow-list, forwarding the client's id to nodes, losing the key id, the unique-peer check, the key-separation check, the layer-tiling check, or the digest's length prefix makes a test fail. Dropping only the request-level TTL bound does not, because the plan validation repeats it (defense in depth).
- C++ runtime (`distributed-ai-model-network`, g++ 14, libsodium 1.0.20, `P2PGPU_WERROR=ON`): full build passes, `ctest` 11/11. `test_runtime` 162/162 including the vector: both stages authorize, a second use is a replay, an expired plan, another key and an untrusted gateway id are refused, and all 2,248 single-bit flips of the 281-byte encoded plan are refused. A tampered vector file makes it fail. `test_runtime` now also shows the GCC `-Wfree-nonheap-object` false positive from `bytes.hpp` `put_u8` that the CMake file already documents and keeps non-fatal, because it now includes `stage_protocol.hpp`.
- The vector was re-encoded from its fields by an independent Python script and its signature verified with the `cryptography` package.
- The real gateway binary (`GATEWAY_PLAN_KEY_FILE` set, JSON logs): the key file was created 0600, `GET /v1/admin/plans/key` and `POST /v1/admin/plans` answered 200, a bad plan 400, and the audit line was written. The live plan from that run, fed to `test_runtime` through `P2PGPU_PLAN_VECTOR`, passed all of the C++ checks above (decode, Ed25519 verification, authorization for both stages, replay, 2,248 bit flips).
- The real gateway binary with `GATEWAY_LOG_FORMAT=json` and the Go node through the entrypoint: `deploy/smoke.py` 16/16 with approval on, and all 23 log lines were valid JSON, including the node attach and approval messages.
- `gitleaks dir` (8.30.1, the repository's pinned version and config) on the working tree: no finding in tracked or new files (the only findings were in git-ignored local `.env` files and `.next` build output). `docker compose config` passes for the root file.
- Docker on the maintainer's Windows 11 / Docker Desktop, commit `15c7d60`: `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <lang>` passed for all five node images, 193 PASS / 0 FAIL each (as for PR #38). `deploy/compose.yml` passed for all five images with approval off (11/11 each) and on (16/16 each). In the `p2p-ai/gateway:go` image with `GATEWAY_PLAN_KEY_FILE` and `GATEWAY_LOG_FORMAT=json`: 8 PASS / 0 FAIL (`GET /v1/admin/plans/key` 200 with `gateway_id`, `public_key_hex` and `trust_line`; a valid plan 200 with `plan_b64` and `plan_sha256`; a plan with a layer gap 400; no admin key 401; the key file mode 600; every log line valid JSON, one `plan signed` line, and the admin key in no log line).

## 2026-11-08 - Node approval in the Go gateway; node images report their real hardware

### Added
- Go gateway: operator approval of attached nodes. `GATEWAY_NODE_REQUIRE_APPROVAL=true` keeps a new node out of routing until an admin approves its peer id, and the approval sets the most VRAM, RAM and CPU cores the gateway believes for it; higher claims are cut down to the limits and logged. `GATEWAY_NODE_APPROVALS_FILE` keeps approvals across restarts (owner-only, atomic). New admin endpoints `GET /v1/admin/nodes/attached`, `POST /v1/admin/nodes/approve` and `DELETE /v1/admin/nodes/approved/{peer_id}`. Off by default. Documented in [features/node-approval.md](features/node-approval.md) and `P2P-AI-Gateways/SPEC.md`.
- Node image entrypoint: `P2P_NODE_CPU_CORES`, `P2P_NODE_RAM_GB` and `P2P_NODE_GPUS` (`none` or `vendor:model:vram_gb[,...]`). Without them it reports the container's cgroup v2 CPU and memory limits, and the node detects whatever is still missing. Passed through in `deploy/peer-node/compose.yml` and `.env.example`.
- `deploy/smoke.py`: checks that the attached node reports its CPU cores and RAM, and that approval is off unless configured. With `SMOKE_NODE_APPROVAL=true` (set from `GATEWAY_NODE_REQUIRE_APPROVAL` in `deploy/compose.yml`) it also checks that the unapproved node gets no work, approves it with small limits, checks that routing uses the limits instead of the claim, and revokes the approval.

### Changed
- `GET /v1/status` node entries also show `ram_gb` and `cpu_cores`, the values routing uses (after any approval cap).
- The entrypoint no longer writes a fixed `hardware` block (2 cores, 4 GB, no GPU) for every machine; it writes only the keys it knows.
- `deploy/Dockerfile.node.python` no longer switches GPU probing off; like the other images it probes, and `P2P_NODE_GPUS=none` switches probing off in all five.
- Root `docker-compose.yml` passes `GATEWAY_NODE_REQUIRE_APPROVAL` (default `false`) and `GATEWAY_NODE_APPROVALS_FILE` to the gateway; `deploy/compose.yml` passes the first.
- Docs: DEPLOYMENT.md production checklist (new item 5, approve nodes), [configuration/docker-compose.md](configuration/docker-compose.md), [configuration/peer-node-compose.md](configuration/peer-node-compose.md) (hardware keys, approval, limitations), [commands/node-entrypoint.md](commands/node-entrypoint.md), `deploy/README.md`, [production-readiness.md](production-readiness.md), [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md) (section 1 items ticked, PR #37 merged) and the docs index.

### Removed
- `deploy/Dockerfile.gateway.fixed` and `deploy/entrypoint.sh` from the "Push" commit (`3a6d2fd`). Nothing built or ran them, and the entrypoint changed file ownership as root.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass, with six new tests in `node_approval_test.go` (no work before approval, claims capped, dispatch refuses an unapproved node, admin API auth and validation, persistence and file checks, config). Mutation checks: removing the dispatch check, the hardware cap, the file-mode check, or both routing gates makes a test fail. Removing only one routing gate does not, because the other one covers it (defense in depth).
- The entrypoint's hardware section: 35 cases with fake cgroup files, operator values, GPU lists and injection attempts, each producing valid JSON or exit 2. `sh -n` passes. The five-language local run (real gateway, real node binaries, mock Ollama) passes again.
- `deploy/smoke.py` against the real gateway binary and the Go node through the entrypoint: 11/11 with approval off, 16/16 with approval on, and the approvals file was written 0600.
- `docker compose config -q` passes for the root file, `deploy/compose.yml` and `deploy/peer-node/compose.yml`.
- Docker on the maintainer's Windows 11 / Docker Desktop, commit `ca0e152`: `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <lang>` passed for all five node images, 193 PASS / 0 FAIL each (189 before, plus the two new smoke checks in both of its normal smoke runs). `deploy/compose.yml` passed for all five images with approval off (11/11 each) and with `GATEWAY_NODE_REQUIRE_APPROVAL=true` (16/16 each: no work before approval, 503, approval with limits, routing with the limits, chat, revoke).

## 2026-11-07 - Compose without NodeBridge: nodes attach to the gateway, peer-node file

### Added
- [`deploy/peer-node/compose.yml`](../deploy/peer-node/compose.yml) and `.env.example`: what a compute supplier runs, only `ollama` and `p2p-node`, attached to a gateway on another machine. `https://` is required, the enrollment token is a Compose secret file, optional CA bundle and certificate pin, Ollama on an internal network only the node joins, and a one-shot `model-init` (profile `init`) for downloads. Documented in [configuration/peer-node-compose.md](configuration/peer-node-compose.md).
- `deploy/node-native-entrypoint.sh`: one entrypoint for all five node images. It turns `P2P_NODE_*` variables into the node config, checks each value against an allow-list, takes the token from a file (`P2P_NODE_ENROLL_TOKEN_FILE`) or, in development, from `P2P_NODE_ENROLL_TOKEN` (moved to an owner-only tmpfs file and removed from the environment), and supports `P2P_NODE_REQUIRE_HTTPS`, `P2P_NODE_TLS_CA_FILE` and `P2P_NODE_TLS_PIN_SHA256`. Documented in [commands/node-entrypoint.md](commands/node-entrypoint.md).
- `scripts/p2p.py docker-p2p --node-lang {python,go,rust,typescript,cpp}` (default `python`).
- `.gitattributes`: `*.sh` always checked out with LF, so Git for Windows' CRLF conversion cannot break the node images' shell entrypoint.
- DEPLOYMENT.md: "How a node joins a gateway, in plain words", a "Run a peer node" section, the node port health checks and node troubleshooting rows.

### Changed
- Root `docker-compose.yml`: the `bridge` and `bridge-keygen` services and their `p2p_bridge_key`, `p2p_bridge_pub` and `node_data` volumes are gone. The gateway listens on 8080 (API) and 8090 (nodes, not published), joins `provider_control`, keeps its node-signing key on `gateway_data` and writes the public key to the new `gateway_pub` volume. The new `p2p-node` service (profile `p2p-node`, image picked by `NODE_LANG`) mounts `gateway_pub` read-only at `/keys` and connects to `http://gateway:8090`. The development layout is now gateway, p2p-node, provider Ollama, web and the loopback ingress. PostgreSQL stays out because nothing reads it.
- `deploy/compose.yml` rewritten the same way (gateway, one node, mock Ollama, smoke) and its gateway build context fixed (`..`, not `.`).
- Gateway container back to least privilege in both Compose files: no added capabilities, read-only root filesystem, tmpfs `/tmp` (the "Push" commit had added `CHOWN`, `SETUID`, `SETGID` and `read_only: false`). `deploy/Dockerfile.gateway(.go)` create `/data` (0700) and `/pub` (0755) owned by the service user, and expose 8080 and 8090.
- All five `deploy/Dockerfile.node.<lang>` images use the shared entrypoint (`CMD ["run"]`; any other argument goes to the node, for example `--version`). `deploy/Dockerfile.node` is now only the test-tools image (mock Ollama and smoke).
- `scripts/p2p.py`: no bridge steps; builds the probe image before the network check; waits up to 180 s for the node and ingress.
- `scripts/p2p-network-check.py`: expects the bridge-less network sets; waits until the gateway's node port reports the node attached; node probes run in a throw-away sidecar in the node's network namespace (no capabilities, read-only, unprivileged), because the Go, Rust and C++ images have no Python; checks node to gateway:8090, node cannot reach web or resolve ingress, web and ingress cannot reach the node, and `/v1/node/identity` answers 404 through the API port.
- `deploy/smoke.py`: node name from `SMOKE_NODE_NAME` (allow-listed). CI `component-stack` and trivy image list updated.
- `docker-compose.direct.yml` sets `GATEWAY_ALLOW_PRIVATE_NODES=true` explicitly, because the base file now sets `false`.
- Docs: README, DEPLOYMENT.md, `deploy/README.md`, [configuration/docker-compose.md](configuration/docker-compose.md) (rewritten), [commands/p2p-docker-smoke.md](commands/p2p-docker-smoke.md), [commands/compose-smoke.md](commands/compose-smoke.md), [universal-architecture.md](universal-architecture.md), `scripts/README.md`, NEXT_TODO (diagram, 0.6, P0.1, P0.2, principles), [MASTER-TODO.md](MASTER-TODO.md) section 1, STATUS.md and the docs index. The NodeBridge README now says it is kept only for the Python, TypeScript and Rust gateways.

### Fixed
- `P2P-AI-Gateways/SPEC.md` linked to a `docs/ROADMAP.md` that does not exist.
- Go node image would not start: Alpine's musl regex refuses repeat bounds above 255, so the entrypoint's token pattern `[!-~]{16,512}` was a "bad regex" and every token was rejected (the node failed closed with exit 2). The pattern is now `[!-~]+` with the 16-512 length checked separately. Found by the Docker run on the maintainer's machine; the Debian and Ubuntu based images were not affected.

### Removed
- `deploy/node-config.json`, `deploy/generate_node_config.py` and `deploy/node_entrypoint.py` (the Python-only node config path, replaced by the shared entrypoint).
- The root `.env` is no longer tracked. Commit `3a6d2fd` had added it with development secrets; they should be rotated (see SECURITY-LOG, same date).

### Verification
- `docker compose config -q` passes for the root file with every profile combination and all five `NODE_LANG` values, the direct overlay, `deploy/compose.yml` (with and without `test`) and `deploy/peer-node/compose.yml` (with and without `init`).
- The entrypoint, with its container paths mapped to local files, in front of the real Go, Rust, TypeScript, C++ and Python node binaries and the real gateway binary with a mock Ollama: every language attached and answered a chat; the token was absent from the node's environment and config; `/tmp/enroll_token` was 0600; no token, a short token, and TLS settings with an `http://` URL each exited 2. `sh -n` passes.
- `py_compile` of the changed scripts, the network checker's unit tests (3 pass), and the CI workflow YAML parses.
- Docker on the maintainer's Windows 11 / Docker Desktop: `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <lang>` passed for all five node images, 189 checks and 0 failures each (python, rust, typescript, cpp on `2d30100`; go on `f8a9305`, after the musl fix below).
- `deploy/compose.yml` (gateway, one node, mock Ollama, smoke) on the same machine under its own project name, with the host port 8080 left out by a test-only override because the maintainer's own stack uses it: 9/9 smoke checks for each of the five node images.
- Not yet run: Linux Docker Engine, a peer node against a remote gateway over TLS.

## 2026-11-07 - Roadmap and to-do list rebuilt from a scan of every Markdown file

### Changed
- [MASTER-TODO.md](MASTER-TODO.md) rewritten as one list of every open goal, grouped into 14 areas, each with the document it came from. Built from all 122 tracked `.md` files (planning documents read in full; the rest searched for open boxes, `TODO`, `TODO(security)`, planned/future/missing/pending items and limitations sections). Adds goals that were only in feature pages, security logs or legacy folders (for example Redis Sentinel, backup pins, CSP nonces, web read-only root filesystem, SAN-based runtime identity, Sybil resistance) and a list of out-of-date documents.
- [platform-roadmap.md](platform-roadmap.md): new section 0 mapping every roadmap and plan document; the 2026-11-07 decision that the Go gateway accepts nodes itself (no bridge container; dev stack gateway, p2p-node, ollama, web; PostgreSQL optional); a plain-language description of how a node joins a gateway; phase 0 and 1 updated; tracks that run beside the phases; new open questions (attached nodes per replica, self-reported hardware, NodeBridge for the other gateways).
- [../NEXT_TODO.md](../NEXT_TODO.md): header brought to 2026-11-07; new section 0.6 for the connection layout; native NODE-SPEC enrollment and sprint item A7 marked partial with their evidence; A8 marked blocked by the Actions minutes.
- [../STATUS.md](../STATUS.md), [production-readiness.md](production-readiness.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) (R-053 and header), README and the docs index updated with the 2026-11-07 results.

## 2026-11-07 - Nodes connect straight to the Go gateway (NodeBridge built in)

### Added
- Go gateway node attachment listener, `GATEWAY_NODE_LISTEN` (for example `0.0.0.0:8090`), in `P2P-AI-Gateways/Go/internal/gateway/node_attach.go`. It does in-process what the separate NodeBridge container did: NODE-SPEC hello/auth/capabilities/heartbeat/events/command_result, Ed25519-signed commands, and chat delivered to the node and streamed back in Ollama form, so routing, failover, metering and the OpenAI/Ollama routes treat an attached node like any other. A node that stops polling is failed over within the heartbeat timeout.
- `GATEWAY_NODE_KEY_FILE` (the gateway generates its own command-signing key, owner-only), `GATEWAY_NODE_PUBKEY_FILE` (publishes only the public key, for example to a volume nodes mount), `GATEWAY_NODE_ALLOWED_PEERS` (optional identity allow-list) and `GET /v1/node/identity` on the node listener. Documented in `P2P-AI-Gateways/SPEC.md`.
- Node config `enroll_token_file` in all five nodes: the gateway enrollment token is read from its own file and sent as a bearer token on `hello`. NODE-SPEC section 10.

### Changed
- `/v1/node/*` is no longer served on the API listener at all (404); `GATEWAY_NATIVE_NODES` and the half-finished native routes in `node_enroll.go` are removed, replaced by the node listener.

### Verification
- Go gateway `go vet`, `go test -race ./...`: 14 new tests in `node_attach_test.go` (token required and nothing registered without it, bad signature and nonce replay refused, allow-list, bounded pending table, key file 0600 and refused when readable by others, config rules, identity endpoint, a fake node end to end over chat, Ollama streaming and OpenAI routes, rejected job and unloaded model fail closed, offline and silent nodes fail fast). Mutation checks: removing the token check or the signature check fails the tests.
- Local end to end with real binaries: the gateway binary plus the real Go, Rust, TypeScript, C++ and Python node binaries against a mock Ollama. Every node attached with the token and answered `/api/chat` (JSON and streaming) and `/v1/chat/completions`; a node without the token was refused.
- Node suites: Go `go test -race`, Rust 17 + 12, TypeScript 69 pass, C++ 40/40, Python 74 passed (each with new `enroll_token_file` tests).

## 2026-11-07 - auto_load in every node language

### Added
- `auto_load` (default `false`) in the Go, Rust, TypeScript and C++ nodes, matching the Python node: when Ollama has no model loaded, for example after it restarts, the node loads the first allowed model that is already installed, on a background thread, one at a time. It never pulls and is skipped when `max_loaded_models` is 0. The Python node gained the same `max_loaded_models` guard. NODE-SPEC section 10, `P2P-AI-Nodes/docs/FEATURES.md` and `SECURITY.md` updated.
- Tests per language: recovery after an Ollama restart, off by default, never pulls a model that is not installed, no load without a model slot, non-boolean value rejected.

### Verification
- Go `go test -race ./...`; Rust `cargo test` (17 integration + 11 unit); TypeScript `npm test` (68 pass, 1 skipped); C++ `p2pnode_tests` 39/39; Python `pytest` 72 passed, 1 skipped.
- The C++ node was built here with dependency sources fetched through the Go module proxy (json 3.11.3, zlib 1.3.1, Monocypher 4.0.2 by commit) and httplib 0.61.0, because the pinned httplib 0.62.0 download is blocked on this runner. The Docker image still builds with the pinned, hash-checked 0.62.0.

## 2026-11-07 - Lock down native node enrollment in the Go gateway

### Security
- The native NODE-SPEC routes `/v1/node/hello`, `/auth`, `/capabilities`, `/heartbeat`, `/events` and `/command_result` (added in `584a8e3`) needed no enrollment token. Any client that could reach the gateway (ingress forwards every path) could register its own key, pass `auth` with its own signature, advertise a GPU and be routed other users' prompts. They are now **off by default** (404, like an unknown route) and only served with the new `GATEWAY_NATIVE_NODES=true`, which also requires `GATEWAY_ENROLL_TOKEN`; `hello` must present that token. Peer ids are validated and the pending-enrollment table is capped at 1024 entries, with unfinished hellos dropped after 2 minutes. See [SECURITY-LOG.md](SECURITY-LOG.md).
- `Config.Validate`: a valid TLS certificate pair ended the checks early, so with TLS on an empty `GATEWAY_WORKSPACE_DIR` or a tiny `GATEWAY_MAX_ATTACHMENT_BYTES` was accepted. The TLS check now runs after all the others.

### Added
- `GATEWAY_NATIVE_NODES` (Go gateway, default `false`), documented in `P2P-AI-Gateways/SPEC.md`.
- Tests in `P2P-AI-Gateways/Go/internal/gateway/node_enroll_test.go`: routes off by default, hello refused without or with a wrong token (and nothing registered), enrollment with the token, full table answers 503, config rejects native nodes without a token, TLS no longer skips later checks.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass. Mutation checks: removing the token check in `nodeHello` fails `TestNativeNodeHelloRequiresEnrollToken`; restoring the early TLS exit fails `TestValidateTLSDoesNotSkipLaterChecks`.

## 2026-11-07 - Repair main after the conflicted "Push" commit

### Fixed
- Commit `584a8e3` was pushed with unresolved stash-pop conflict markers in 9 files, so the Go gateway did not compile, `.github/workflows/ci-cd.yml` and `docker-compose.yml` did not parse, and `deploy/smoke.py` had a syntax error. All 9 files are resolved:
  - `P2P-AI-Gateways/Go/internal/gateway/config.go`: the `Config` struct keeps the fields of both sides (`P2POnly` from upstream; `GatewayID`, `MaxAttachmentBytes`, `AttachmentDir`, `WorkspaceDir` from the attachment/workspace work).
  - `docker-compose.yml`, `.github/workflows/ci-cd.yml`, `deploy/smoke.py`, `docs/configuration/docker-compose.md`, `docs/README.md`, `scripts/README.md`: the P2P-only (#36) side. The other side re-added direct gateway/web host ports (which clash with `ingress`), `GATEWAY_OLLAMA_URL: http://ollama:11434` (forbidden by `GATEWAY_P2P_ONLY`) and an ineffective node status port.
  - `STATUS.md`: upstream entries plus the handoff-order line.
  - `docs/features/file-attachments-and-agentic-workspaces.md`: both sides were the same text (one CRLF, one LF); the LF copy is kept.
- `docker compose --profile node` failed to load ("service node depends on undefined service ollama"). The `node` service now depends on `p2p-ollama` (shared by the `node` and `p2p-node` profiles), joins `provider_backend` to reach it, and `deploy/node-config.json` / `deploy/generate_node_config.py` default to `http://p2p-ollama:11434`.
- Legacy `ollama` / `ollama-model-init` services: restored `OLLAMA_KEEP_ALIVE: "-1"` and the pull-and-warm-up command from #36, which the conflicted commit had reverted.
- `docs/SECURITY-LOG.md` and `P2P-AI-Gateways/SPEC.md`: repaired double-encoded characters (`â€”` back to `—`, `â†”` to `↔`, `â‰¥` to `≥`).
- Go node workspace (`P2P-AI-Nodes/Go/internal/node/workspace.go`): backslash paths such as `..\secret` were accepted on Linux (the existing test `TestWorkspaceAcquireAndResolve` failed); ZIP directory entries (`dir/`) were written as empty files, so archives with folder entries failed to extract; the extracted-size cap now counts real decompressed bytes. New tests `TestWorkspaceRejectsPortableTraversal` and `TestWorkspaceExtractZipWithDirectoryEntries`.
- `gofmt` applied to `p2p_only_test.go`, `node.go`, `workspace.go`.
- `p2p-model-init` and `ollama-model-init` could never download a model: `ollama pull` is executed by the Ollama server, and the serving Ollama is on an internal network with no DNS or internet (first Docker run on the maintainer's PC: `lookup registry.ollama.ai ... server misbehaving`). Each init job now starts its own loopback-only Ollama on the shared model volume, pulls over `model_egress`, stops it, and warms the model up on the serving Ollama. The warm-up now reads stdin from `/dev/null`: `ollama run` also reads piped stdin and `docker compose run` keeps it open, so the warm-up hung forever (run 2).
- `deploy/smoke.py` required the gateway node to be named exactly `docker-live-node`, but NodeBridge registers peers as `<node_name>-<6 hex of peer id>`, so the check could never pass (Docker run 3). It now matches that exact pattern, which still rejects a static Ollama node or any other peer.
- Python node did not recover after its provider Ollama restarted: it stayed online but reported no loaded model, so every chat got `model not loaded on node` (503) (Docker run 4, recovery stage). New opt-in config `auto_load` (default `false`) loads the first allowed, already-installed model in a background thread when none is loaded; never pulls. The Docker node entrypoint turns it on. Tests: `test_auto_load_recovers_after_ollama_restart`, `test_auto_load_off_by_default`, `test_auto_load_config_must_be_bool`.

### Added
- [platform-roadmap.md](platform-roadmap.md): plan for language-aware peers, 4-container per-language dev stacks, peer-node / peer-gateway release packaging, bundled developer images, the gateway of gateways (with a scoped federation role instead of admin access) and pre-bundled MCP toolkits.

### Removed
- Local build/test captures committed by mistake (`comp-log.txt`, `cpp-build-log.txt`, `gpp-log.txt`, `test-all-output.txt`), which contained local user paths, plus a duplicate root `node-config.json` and tracked `__pycache__/*.pyc` files. `.gitignore` now covers the log captures and the root config.

### Verification
- `go vet ./...` and `go test -race ./...` pass for `P2P-AI-Gateways/Go` and `P2P-AI-Nodes/Go`; `gofmt -l` is empty.
- `docker compose config -q` passes for the default stack and the `node`, `p2p-node`, `p2p-node`+`p2p-test`, `cache`, `test` profiles, the direct overlay, and `deploy/compose.yml`.
- Python: `scripts` unittests (3) and `P2P-AI-Nodes/Python` pytest (68 passed, 1 skipped).
- TypeScript node `npm test` (66 pass), Rust node `cargo test` (25 pass), C++ runtime with GCC 14 (`ctest` 11/11).
- **Docker, real Ollama, on the maintainer's Windows 11 / Docker Desktop host:** `python scripts/p2p.py docker-p2p --model llama3.2:1b` exit 0, 201 PASS / 0 FAIL (2026-11-07, run 5). Covers model download, 17 network-isolation and 2 ingress checks (run 4 times), real chat gateway → NodeBridge → Python node → provider Ollama, the authenticated web smoke (21/21), both outage stages failing closed, and recovery after the provider Ollama restarts. Runs 1-4 found the init, warm-up, smoke-name and auto-load bugs fixed above.
- Not run here: the C++ node build (its CMake fetches GitHub release archives, which this runner cannot download) and the Python gateway tests (`aiohttp` not installed). Neither was changed by this repair; the C++ node is built inside `deploy/Dockerfile.node.cpp` on the Docker test run.

## 2026-11-04 - Planned peer capability and artifact workflow roadmap

Added roadmap documentation for:
- Peer programming-language and workspace capability reporting.
- Rich command execution evidence including exit codes and logs.
- Language-aware peer routing.
- Pre-bundled language-specific Docker image planning.
- Public aggregate gateway networking options.

Security impact: These are planning notes only and do not change runtime behavior. Future capability claims must be advisory-only; runtime authorization and artifact controls must remain server-side.

## 2026-11-04 - Planned peer capability and artifact workflow roadmap

Added planning notes for:
- Peer programming-language and workspace capability reporting.
- Rich command execution evidence, including exit codes and logs.
- Language-aware peer routing.
- Pre-bundled language-specific Docker images.
- Public aggregate gateway networking options.

### Security impact
Planned capabilities are documented as future work. They do not change active runtime behavior. Future capability claims must be treated as advisory-only and runtime authorization must remain server-side.

## 2026-11-04
### Changed
- Go gateway chat canonicalization now supports `attachments` and `workspace_id`, with owner-scoped attachment resolution during inference.
- Workspaces can be resolved or created from session/API-key identity during chat processing.

### Verification
- `go test ./internal/gateway/` passed.
- `TestChatWithAttachmentResolves` passed.

## 2026-11-04
### Added
- Go gateway workspace metadata API and store: create/resume, list, get, delete by owner and session.
- Gateway configuration: `GATEWAY_WORKSPACE_DIR`.

### Security
- Owner-scoped workspace access and short-lived expiring metadata records.

### Verification
- `go test ./internal/gateway/` passed.
- `TestWorkspaceLifecycle` passed.

## 2026-11-04
### Added
- Go gateway attachment store and `/v1/files` lifecycle API: direct upload, list, metadata read, content download, delete.
- Gateway configuration: `GATEWAY_ATTACHMENT_DIR` and `GATEWAY_MAX_ATTACHMENT_BYTES`.
- `internal/gateway/attachments.go`: durable indexed attachment store with ownership, path-safety, SHA-256, and atomic writes.
- Tests: `TestAttachmentLifecycle`, `TestAttachmentLimits`, `TestAttachmentFilenameSafety`.

### Security
- Owner-scoped reads/deletes, random storage names, sanitized filenames, bounded uploads, and attachment downloads with `nosniff`.

## 2026-11-04
### Added
- Go gateway `/v1/node/{hello,auth,capabilities,heartbeat,events,command_result}` enrollment surface for agent nodes.
- Go node capability reporting now includes currently pulled Ollama model names, so the scheduler can route to agent nodes.

### Changed
- Go gateway agent capability handling now records reported model names in the shared registry.
- Runtime parity changes were also applied to Python, TypeScript, Rust, and C++ node runtimes for `models` capability reporting.

### Verification
- `go test ./...` (Go node), `go test ./internal/gateway/` (Go gateway), `./scripts/test-all.ps1`, Go-only `e2e-matrix.ps1`, and Go-only `e2e-tiers.ps1 -Web` completed successfully.

# Changelog

## 2026-11-04
### Added
- docs/MASTER-TODO.md as the unified implementation and verification checklist.
- Linked MASTER-TODO.md in docs/README.md.

### Changed
- Runtime C++ TCP transport now sends in 1 MiB bounded chunks so deadline-based CWE-400 behavior remains enforced on Windows/WinLibs.

### Verification
- Docker Compose core stack passed and gateway /health reported nodes_online 1.
- test-all.ps1 passes through all component suites including Node C++ and Runtime C++ (8/8).


## 2026-11-02
### Changed
- Ollama host port mapping commented out in docker-compose.yml to prevent conflict with host Ollama instance; internal service communication unchanged.
- Clarified in documentation that example gateway URLs showing .example.com domains and port 8443 are for production TLS installations; for local testing without TLS, use http://127.0.0.1:8080.

## 2026-11-03
### Changed
- Ollama host port mapping commented out to prevent conflict with host Ollama instance; internal communication via service name unchanged.

## 2026-11-02
### Fixed
- C++ runtime tests: the runtime image (now Ubuntu 26.04 after #25) would not build, because its newer GCC rejected an unchecked buffer read in the two-stage test rig under `-Werror`. The mock stage now checks its input size. See distributed-ai-model-network/docs/CHANGELOG.md.
### Changed
- CI: every job now has a `timeout-minutes` limit (10 to 45 minutes, about three times its normal run time). Without one, a hung step holds a runner for GitHub's 360-minute default; on this private repository that uses up the monthly Actions minutes (Windows minutes count double).
- CI: the `compose-smoke` job's checkout pin now matches the `actions/checkout` v7.0.1 pin that Dependabot (#26) gave every other job.
- docs/features/ci-security-scanning.md: the dependency table lists the current base images (#25: node 26, python 3.13, ubuntu 26.04) and Action versions (#26).
### Added
- Go gateway: Prometheus metrics at `GET /metrics`. The metrics cover requests by route class and status class, request duration histograms (including streams), API error codes, authentication failures, in-flight requests, online and offline nodes, shared-state use and build info. The endpoint is off unless `GATEWAY_METRICS_TOKEN` is set, and only that token can read it. Labels come from fixed sets, so no request data appears in the output. Standard library only. The root compose file passes the token through, and the `compose-smoke` CI job checks the endpoint. See docs/features/gateway-metrics.md.
### Fixed
- Go gateway README: the key-creation example used `monthly_tokens` (ignored by the gateway). It now uses `monthly_token_cap`. The README also no longer claims "standard library only", since go-redis is used for shared state.
### Changed
- [production-readiness.md](production-readiness.md) brought up to date. It still said CI had never run on GitHub, Docker had never run and the Rust gateway had no TLS. Each row now gives the current evidence, and the known blockers are listed one per line.
### Added
- CI job `compose-smoke`: starts the root `docker-compose.yml` stack (pinned Ollama with `llama3.2:1b`, the Go gateway and the web app, built from the commit) and runs the new `scripts/compose-smoke.py`: 21 checks covering gateway and web authentication, chat through the gateway and through the web, the web session and CSRF checks, gateway API keys surviving a gateway restart, and key revocation. Secrets are random per run and masked. `build-images` now also waits for this job. See docs/commands/compose-smoke.md.
### Fixed
- Root compose stack: gateway API keys were lost whenever the gateway container restarted, because no `GATEWAY_STATE_FILE` was set and the root filesystem is read-only. The gateway now keeps its state on a new `gateway_data` volume (`/data/gateway-state.json`), and the gateway image creates `/data` owned by the service user.
- Go gateway: a failed state-file save was silent and dropped the pending changes. It is now logged once and retried on the next tick, and the file is written through a fresh owner-only temporary file that is flushed before the rename. A state file that exists but cannot be read or parsed now stops start-up instead of being ignored and then overwritten. A stored record can no longer replace the root admin key. A refused start no longer leaves the listening port bound.
- DEPLOYMENT.md: the key-creation example used `monthly_tokens`, which the gateway ignores, so the cap silently fell back to the default. It now uses `monthly_token_cap` and sends a JSON content type.
### Added
- Go gateway: per-key concurrency limits (`GATEWAY_MAX_CONCURRENT_PER_KEY`) are deployment-wide when `GATEWAY_REDIS_URL` is set. Each in-flight request of a non-admin key holds a lease in Redis, taken by one atomic Lua script and renewed every 10 seconds. A crashed replica's leases expire after 30 seconds. If Redis cannot answer, the request is refused with 503 `shared_state_unavailable`. The global limit stays per replica on purpose. 3 new tests, one of them with two gateways on one in-memory Redis. See docs/features/gateway-shared-state.md.
### Fixed
- Go gateway: concurrent requests could all pass the per-key and global concurrency checks before any of them was counted, because the counters were raised only after planning. The slot is now reserved in the same critical section as the check. Finished keys are also removed from the in-flight map instead of staying at 0 forever.
### Fixed
- C++ node: the identity key file was created world-readable under a typical umask. It is now created 0600 with `O_EXCL`, checked with `fstat` on every start (tightened if this user owns it, refused otherwise), and the seed and signing key are wiped after use. Details: P2P-AI-Nodes/docs/SECURITY-LOG.md.
### Removed
- Root `docker-compose.yml`: the PostgreSQL service, its `postgres_data` volume and the required `POSTGRES_PASSWORD`. Nothing used them: the web app stores its data in SQLite. The web service received the database password in an unused `DATABASE_URL`. `scripts/dev-stack` and CI no longer create or pass the password.
### Changed
- Root compose `web` service: the SQLite database is kept on a new `web_data` volume (`DB_PATH=/data/p2p.db`), so it survives container rebuilds. The service drops all Linux capabilities and sets `no-new-privileges`. Optional `WEB_GATEWAY_API_KEY`, `WEB_ADMIN_EMAIL` and `WEB_ADMIN_PASSWORD` are passed through for gateway mode and the first-admin bootstrap.
- `DEPLOYMENT.md` rewritten to match the code. The old guide promised default logins ("admin / any password") that do not exist, claimed all control-plane traffic used mTLS, and described PostgreSQL, the legacy gateway and web API routes that are gone. The web README, the quickstart tutorial and `scripts/README.md` were corrected the same way.
### Added
- [docs/configuration/docker-compose.md](configuration/docker-compose.md): every service, variable and security setting of the root compose file.
- C++ runtime: `p2p_stage_worker`, the first shipped binary that serves sharded inference over the network. It runs the tail stage behind the mTLS listener and only accepts gateway-signed plans for its pinned model. It has no plaintext mode and keeps a persistent replay ledger. `--print-public-key` helps set up peers' trust files. Docs: [commands/p2p-stage-worker.md](commands/p2p-stage-worker.md), [files/stage-worker-files.md](files/stage-worker-files.md).
### Fixed
- C++ runtime: the plan ledger only dropped expired entries at load time, so a long-running tail would have refused every plan after 4096 sessions. Expired entries are now dropped as new plans are added, and the file is rewritten atomically with owner-only permissions.
- Web image (`p2p-ai/web`, published to GHCR): the root `docker-compose.yml` built it from an inline recipe with an unpinned `node:22-alpine`, `npm install` that ignored `package-lock.json`, all dev dependencies and npm itself, so the new trivy image gate failed on 10 fixable HIGH findings inside npm's bundled packages. The compose service now builds `p2p-ai-model-network/web/Dockerfile`: digest-pinned base, `npm ci`, a Next.js standalone server (`NEXT_OUTPUT_STANDALONE=1` in the image build only; local `next start` and the e2e tests are unchanged), no npm, npx, corepack or yarn in the runtime stage, root-owned application files and a writable `/data` for SQLite only. A new `.dockerignore` keeps `.env*`, keys, local data and `node_modules` out of the build context. See docs/files/web-dockerignore.md.
### Added
- Go gateway: the node registry and job status are shared across replicas when `GATEWAY_REDIS_URL` is set. A node registered through one replica sends heartbeats through any other, every replica routes to it, and `GET /v1/jobs/{id}` answers on every replica (owner or admin only). Each replica keeps a local routing cache refreshed from Redis every 2 seconds. Register, heartbeat, remove and prune are atomic Lua scripts on the Redis clock, and records read back are validated again, including the SSRF endpoint check. Node operations that cannot reach Redis answer 503 (`shared_state_unavailable`), never 401. A node can no longer evict the replica's static `local-ollama` node by registering under its name. 5 new tests run two gateways on one in-memory Redis. See docs/features/gateway-shared-state.md.
- C++ runtime: the two-stage (head/tail) protocol runs over mTLS with plaintext disallowed, and the peer's certificate CN must equal the signed plan's peer id on both sides. `send()` on the mTLS and plain transports now has a deadline (default 10 s), so a peer that stops reading can no longer stall a worker forever. The plain transport also no longer risks SIGPIPE. `mtls_loopback` grew to 14 cases (49 checks). Details: distributed-ai-model-network/docs/features/mtls-transport.md and sharded-inference.md.
- CI supply-chain scanning. New `secret-scan` job: gitleaks 8.30.1 over the full git history, with redacted output. `trivy config` (Dockerfile and IaC misconfigurations, HIGH and above) runs in `security-scans`. `component-stack` now also builds the web image and runs `trivy image` on all five images (fixable HIGH and CRITICAL fail the job; full JSON reports are uploaded as the `trivy-image-reports` artifact). `build-images` scans the exact commit-SHA images before logging in to GHCR and pushing. `scripts/ci-install-scanners.sh` installs gitleaks and trivy from SHA-256-pinned release archives. `.github/dependabot.yml` proposes monthly grouped GitHub Actions updates. See docs/features/ci-security-scanning.md.
### Changed
- Images: every base image is pinned by digest (python 3.12-slim, golang 1.27-alpine, ubuntu 24.04, node 22-alpine). The gateway runtime moved from Alpine 3.21 (end of support) to Alpine 3.24. In the root `docker-compose.yml`, postgres, redis and ollama are pinned by digest, and ollama moved from `latest` to `0.40.13`. The node and NodeBridge images install hash-pinned runtime locks (`deploy/requirements/{node,bridge}.txt`, `--require-hashes --only-binary=:all:`) instead of `cryptography>=42` and the full dev `requirements.txt`, so pytest is no longer in the bridge image. CI `pip-audit` also audits the two locks, and Dependabot proposes base-image and lock updates. See docs/files/deploy-requirements.md.
- CI: every GitHub Action is pinned to a full commit SHA, with the version as a comment. Every checkout uses `persist-credentials: false`. govulncheck (v1.9.0), cargo-audit (0.22.2) and pip-audit (2.10.1) are installed at exact versions instead of `@latest` and unpinned.
- C++ node: cpp-httplib upgraded from 0.18.3 to 0.62.0, now fetched as the single `httplib.h` pinned by SHA-256. The pin check moved to httplib's session verifier, so the library's own chain and hostname checks run as well. Tests are unchanged and pass (34/34 with TLS, 28/28 without).
### Added
- Go gateway: optional Redis shared state (`GATEWAY_REDIS_URL`, `GATEWAY_REDIS_PREFIX`). Rate limits (atomic Lua token bucket on the Redis clock), monthly usage and API keys are shared by every replica. Quota checks and key lookups fail closed during a Redis outage, and rate limits fall back to the local limiter. Local state-file keys are imported once. 6 new tests run two gateways on one in-memory Redis. New dependency: go-redis v9.23.0, with miniredis v2.40.0 for tests only. go.mod now needs Go 1.26 (CI and the image use 1.27). The root `docker-compose.yml` passes `GATEWAY_REDIS_URL` through. See docs/features/gateway-shared-state.md.
- C++ node: https to the gateway with chain and hostname verification always on, plus `tls.ca_file`, a client certificate (mTLS) and `tls.pin_sha256`, matching the Go and Python nodes. CMake option `P2PNODE_TLS` is ON by default except on Windows. `tests/tls.cpp` adds 7 tests against a local TLS gateway (good path, untrusted CA, hostname mismatch, pin, client certificate, config rules). Before this, the C++ node rejected https and every `tls.*` key. See docs/features/node-gateway-tls.md.
- C++ runtime: `MtlsListener` (server side of mTLS) and the `mtls_loopback` ctest, with real TLS 1.3 handshakes over loopback covering the good path and every fail-closed case. The test found and this change fixes three runtime mTLS bugs: the CRL was never enforced, a client dropping mid-handshake killed the process (SIGPIPE), and `recv()` could hang past its deadline. Details: distributed-ai-model-network/docs/features/mtls-transport.md.
### Changed
- `LICENSE` now names the project, "P2P-AI (Distributed AI Inference Network)", and "Copyright 2026 Johnathan Edward Brown" in a header above the Apache-2.0 text and in the appendix notice, which had still shown the `[yyyy] [name of copyright owner]` placeholder. `NOTICE` uses the same project name.
### Added
- `LICENSE` (Apache License 2.0, verbatim from apache.org) and `NOTICE` (copyright 2026 Johnathan Edward Brown, plus third-party notes). Every `Cargo.toml` and `package.json` now declares `Apache-2.0`. The Rust gateway previously said `MIT` with no licence file, so that was corrected. README, STATUS, NEXT_TODO, production-readiness, traceability (R-017) and LICENSE_PROPOSAL are updated.
### Fixed
- `deploy/` compose smoke was flaky on CI: the Python node samples load as 1-minute loadavg / CPU count, which sits near 100% right after `up --build`, so the 95% overload policy refused the smoke chat job (bridge 503, gateway 502). `deploy/node_entrypoint.py` accepts `P2P_NODE_MAX_CPU_UTIL_PCT` (validated 1-100), and `deploy/compose.yml` sets it to 100 for this CPU/mock stack only.
- `distributed-ai-model-network/Dockerfile` (compose service `p2p-runtime-tests`, published by the `build-images` CI job) built with the `Makefile`, which passed headers as translation units and redefined `_FORTIFY_SOURCE` under `-Werror`, so the first `main` run of image publishing failed. The image now uses the same CMake + CTest recipe as the CI runtime job, on Ubuntu 24.04, and the build fails if any CTest fails.
- Runtime mTLS transport: `SSL_read`/`SSL_write` lengths are clamped to `INT_MAX` before the `size_t` -> `int` narrowing (the rest of the mTLS build and timeout fixes landed with #14).

## 2026-11-01 (containerized dev/integration stack + CI)
### Added
- `deploy/` compose stack (Go gateway + NodeBridge + Python node + test-only mock Ollama, CPU only), smoke test, secret generator; see `deploy/README.md`. CI job `component-stack`.
### Changed (2026-11-02)
- CI: `component-stack` (the `deploy/` stack smoke test) is now the integration gate: it runs after the language jobs pass, and `build-images` waits on it. The old root-compose `integration` job is gone. It built the legacy `p2p-ai-model-network/gateway`, which does not compile, and it had never actually run (it was always skipped behind red jobs). `test_integration.py` stays as a manual harness and is still syntax-checked.
- Root `docker-compose.yml` `gateway` now builds the supported Go gateway (`deploy/Dockerfile.gateway`), takes `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN` and `GATEWAY_SIGNING_KEY` from the environment (required, no defaults), registers local Ollama via `GATEWAY_OLLAMA_URL`, health-checks `/health`, and runs with `cap_drop: ALL`, `no-new-privileges` and a read-only root filesystem.
- `scripts/dev-stack.{sh,ps1}` generate and persist the three gateway secrets the same way as the Postgres password.
- `deploy/Dockerfile.gateway` builds with Go 1.27 (was 1.24, out of support).

## 2026-11-01 (release gate)
### Fixed
- CI workflow was invalid YAML (python job missing `steps:`); every GitHub run failed at parse time.
- web: postcss 8.5.8 -> 8.5.32 (npm audit high).
### Added
- CI jobs: `test-all` (ubuntu + windows, runs scripts/test-all) and `security-scans` (npm audit, govulncheck, cargo audit, pip-audit, CycloneDX SBOM artifact). `.gitleaks.toml` (test key allowlist), `docs/LICENSE_PROPOSAL.md` (no licence chosen).

## 2026-11-01 (follow-up: live tiers, web wiring, vendor-neutral GPU)
### Added
- `scripts/e2e_tiers.py`, `scripts/e2e-tiers.ps1` (`-Web`): live 3-tier + 4th-cluster + compression + synthesis e2e (14/14 on Python and Go gateways) and Playwright 3/3 against the gateway-wired web.
- NodeBridge unit tests (15 pass); bridge forwards optional `accelerator {vendor,backend,name,driver}`.
- Vendor-neutral GPU detection in all node languages: nvidia-smi, rocm-smi, Windows WMI, Apple; `devices[].driver`, `backend` (cuda|rocm|vulkan|metal|directml|cpu); `P2P_NODE_GPU_PROBE=0`; mocked-output tests. Runtime `BackendKind` (CPU/CUDA/ROCm/Vulkan/Metal) + test.
### Changed
- Docs/headers reworded from NVIDIA/CUDA-only to "GPU (NVIDIA CUDA, AMD ROCm/HIP, Vulkan, etc.)"; NODE-SPEC §8, gateway SPEC, NEXT_TODO, STATUS, traceability, production-readiness.
- CI: NodeBridge pytest job; `P2P_NODE_GPU_PROBE=0`. test-all: NodeBridge step, e2e tiers/web with `-E2e`.
### Known gaps
- AMD verified by mocks only; no amd-smi/DXGI; WMI AdapterRAM ≤4 GiB; GPU backends not integrated in the runtime.

## 2026-11-01
### Added
- `P2P-AI-Gateways/NodeBridge`: protocol bridge between NODE-SPEC nodes and the gateway `/v1/nodes/*` + `/api/chat` contract.
- `scripts/e2e_check.py`, `scripts/e2e-matrix.ps1`: live gateway × node e2e (20/20 pass).
- Merged local nodes branch (`p2pnode` for Python/TS/Go/Rust/C++, nodes docs).
### Changed
- `scripts/test-all.{ps1,sh}` run the real per-component commands (CMake/ctest for C++); optional `-E2e`/`--e2e`.
- CI: Go matrix now Gateways/Go, Nodes/Go, worker (legacy gateway excluded); added TypeScript job, CMake/ctest steps, web `npm test`.
- STATUS, NEXT_TODO, production-readiness, traceability updated with evidence and gaps.
### Known issues
- Legacy `p2p-ai-model-network/gateway` does not compile; runtime `Makefile` needs OpenSSL headers.

## [2026-11-02] - Fixed
- Added gateway_data volume mount to gateway service in docker-compose.yml to provide persistent /data directory.

## [2026-11-03] - Fixed
- Added CHOWN capability to gateway service to allow chown of /data volume.

## [2026-11-03] - Fixed
- Added SETUID and SETGID capabilities to gateway service to allow su-exec to drop privileges.

## [2026-11-03] - Fixed
- Corrected Authorization header in web frontend to include Bearer prefix for gateway requests.

## [2026-11-03] - Language

- Added GATEWAY_LANG variable to docker-compose.yml to enable selecting gateway language implementation (default go).

## [2026-11-03] - Language testing

- Tested Docker images for Go, NodeBridge, Python, Rust, TypeScript gateways.
- Go and TypeScript images built and passed health check.
- NodeBridge and Python images started but exited immediately (investigation needed).
- Rust image build failed (possible network/Cargo issue).

## [2026-11-03] - Language image selection
- Added `GATEWAY_LANG`/`NODE_LANG` selection to the root stack and per-language gateway/node Dockerfiles.
- Verified multi-language gateway health and native-node version output.
