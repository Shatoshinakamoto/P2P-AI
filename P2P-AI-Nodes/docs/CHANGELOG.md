# Changelog

## 2026-11-12 - Windows runner: confined jobs get the runner's environment

### Fixed
- Go node, Windows sandbox runner (`internal/sandbox/confine_windows.go`): the job helper passes the environment the
  runner built for the job to the command; before, a command started with the low-integrity token got the account's
  default environment (Go's `os/exec` builds that when no environment is given), so the job's `env` and the fixed
  `PATH` never arrived. New Windows test `TestJobEnvironmentIsTheRunners`; `TestGatewayOSToolScripts` runs the
  gateway's five Windows OS-tool scripts as subtests. See `docs/SECURITY-LOG.md` (2026-11-12).

## 2026-11-12 - Backup pins for the gateway certificate

### Added
- All five nodes: `tls.pin_sha256` holds up to four comma-separated pins (current plus backups); any one must match.
  Go, Python, TypeScript, Rust and C++ tests run against real TLS servers.

### Fixed
- TypeScript: the pin is checked on every request, including requests on a reused keep-alive connection.

## 2026-11-12 - Go node module declares go 1.27.0

### Changed
- Go: `go.mod` `go 1.22` → `go 1.27.0`, so the binaries get secure GODEBUG defaults. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - TypeScript, Rust and C++ nodes answer `model_info` (NODE-SPEC 3.2 "Model metadata")

### Added
- TypeScript, Rust, C++: the `model_info` command and `features: ["embed_v1", "model_info_v1"]`; all five nodes now
  answer it. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Python node answers `model_info` (NODE-SPEC 3.2 "Model metadata")

### Added
- Python: the `model_info` command and `features: ["embed_v1", "model_info_v1"]`. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Go node answers `model_info` (NODE-SPEC 3.2 "Model metadata")

### Added
- Go: the `model_info` command and the feature `model_info_v1`; the other nodes follow. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - C++ node answers `embed` (NODE-SPEC 3.2 "Embeddings")

### Added
- C++: the `embed` command and `features: ["embed_v1"]`; all five nodes now answer `embed`. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Rust node answers `embed` (NODE-SPEC 3.2 "Embeddings")

### Added
- Rust: the `embed` command and `features: ["embed_v1"]`, as in the Go, Python and TypeScript nodes. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - TypeScript node answers `embed` (NODE-SPEC 3.2 "Embeddings")

### Added
- TypeScript: the `embed` command and `features: ["embed_v1"]`, as in the Go and Python nodes. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Python node answers `embed` (NODE-SPEC 3.2 "Embeddings")

### Added
- Python: the `embed` command and `features: ["embed_v1"]`, as in the Go node. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Go node answers `embed` (NODE-SPEC 3.2 "Embeddings")

### Added
- Go: the `embed` command and `features: ["embed_v1"]` in capabilities, so the gateway can route embeddings to the node. The Python, TypeScript, Rust and C++ nodes follow. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - C++ node keeps heartbeating during a model download

### Fixed
- C++: model commands on a model worker thread, as in the other four nodes (NODE-SPEC 3.2 "Model commands"). Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Rust node keeps heartbeating during a model download

### Fixed
- Rust: model commands on a model worker thread, as in Go, Python and TypeScript (NODE-SPEC 3.2 "Model commands"). Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - TypeScript node keeps heartbeating during a model download

### Fixed
- TypeScript: model commands on a background model worker, as in Go and Python (NODE-SPEC 3.2 "Model commands"). Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Go and Python nodes keep heartbeating during a model download

### Fixed
- Go, Python: `load_model`/`unload_model` run on a background model worker (in order, queue of 8, stopped at shutdown), so a long pull no longer stops the heartbeats (NODE-SPEC 3.2 "Model commands"). Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Go node lists only the installed models it serves

### Fixed
- Go: capabilities `models` lists only `allowed_models` (or the default catalog), as the other nodes (CWE-200). Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Python, TypeScript, Rust and C++ nodes report only the models they serve

### Fixed
- Capabilities `models` and `loaded` and heartbeat `status.loaded` list only models in `allowed_models` (or the default catalog when empty), so other models on a shared Ollama are not disclosed (CWE-200), counted, unloaded or treated as loaded by `auto_load` (as the Go node, #364). Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

### Tests
- One new test per node.

## 2026-11-12 - C++ node: sandbox runs with inputs by reference

### Added
- C++ (`src/sandbox.cpp`, `node.cpp`, `http.cpp`, `p2p.hpp`): downloads `run_job` inputs by reference with the grant, checks them against the signed size and SHA-256, and sends them to the runner as `input_data`; lists `node_features: ["inputs_v1"]`. All five nodes now take runs with inputs. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

### Tests
- C++ `tests/integration.cpp`: six new sandbox tests (13 total).

## 2026-11-12 - Rust node: sandbox runs with inputs by reference

### Added
- Rust (`src/sandbox.rs`, `node.rs`, `http.rs`): downloads `run_job` inputs by reference with the grant, checks them against the signed size and SHA-256, and sends them to the runner as `input_data`; lists `node_features: ["inputs_v1"]`. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

### Tests
- Rust `tests/integration.rs` `sandbox_forwarding`: six new tests (13 total).

## 2026-11-12 - TypeScript node: sandbox runs with inputs by reference

### Added
- TypeScript (`src/sandbox.ts`, `node.ts`, `http.ts`): downloads `run_job` inputs by reference with the grant, checks them against the signed size and SHA-256, and sends them to the runner as `input_data`; lists `node_features: ["inputs_v1"]`. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

### Tests
- TypeScript `test/sandbox.test.ts`: six new tests (13 total).

## 2026-11-12 - Python node: sandbox runs with inputs by reference

### Added
- Python (`p2pnode/sandbox.py`, `node.py`, `httpx.py`): downloads `run_job` inputs by reference with the grant, checks them against the signed size and SHA-256, and sends them to the runner as `input_data`; lists `node_features: ["inputs_v1"]`. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

### Tests
- Python `tests/test_sandbox.py`: six new tests (27 total).

## 2026-11-12 - Self-training: a running eval stops at once on Windows

### Fixed
- Python (`p2pnode/httpx.py`): `AbortableStream` reads in 100 ms steps and checks the abort flag; the eval clock is `time.perf_counter()` (`selftrain_eval.py`).
- Rust (`src/abortable.rs`): the 100 ms read timeout is set on the handle that reads, below TLS.
- C++ (`src/http.cpp`): plain-http eval streams use `InterruptibleClient` (cpp-httplib's read interrupt).
- On Windows a shutdown of the socket does not wake a blocked read, so before this a running eval stopped only at the backend's next byte. Found by PC batches st1 to st3. Full entry: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

### Tests
- Python `test_abortable_stream_abort_is_seen_without_a_wake`, `test_abortable_stream_silent_backend_hits_the_idle_limit`; C++ `self_training_stream_abort_is_seen_without_a_wake`.

## 2026-11-12 - Rust and C++ nodes: a 5 s limit for hardware tools

### Fixed
- Rust (`run_tool_within` in `src/models.rs`) and C++ (`run_tool` in the new `src/tool.cpp`): `nvidia-smi`, `rocm-smi`, the Windows WMI query and `vm_stat` now run at most 5 s and are then killed and reaped, as NODE-SPEC section 8 asks and the Go, Python and TypeScript nodes already did. Before, a stuck vendor tool could hold the heartbeat thread and a self-training eval's idle probe. A failing or too slow tool counts as no output; at most 1 MiB of output is kept; stdin and stderr are the null device.
- C++: the tools run from an argument list (`posix_spawnp`, `CreateProcessW`) instead of a shell command string (`popen`).

### Tests
- Rust `tests/tools.rs` (8 tests on Unix, 4 on Windows); C++ `tests/tool.cpp` (11 on POSIX, 5 on Windows), including the GPU probe against a stand-in `nvidia-smi` that hangs.

## 2026-11-12 - Idle-time self-training in the C++ node

### Added
- C++ node: the `self_training` block, the idle detector (`idle_ready`, `idle_blocked_by`), the capabilities summary, the refusal gate for `eval_job` / `train_job` and the `eval_job` worker, as in the other four nodes (`src/selftrain.cpp`, `src/selftrain_eval.cpp`; NODE-SPEC 3.2 and 10). Off by default. Runs the 238 shared `self_training` cases (`tests/selftrain.cpp`, 15 tests) and 19 tests in `tests/integration.cpp`. All five nodes now implement it.
- `StreamAbort` in `src/http.cpp`: a streamed request that another thread can end at once (cpp-httplib's thread-safe `Client::stop()` plus a stop flag checked before sending and before every line); `Ollama::generate` uses it with a 5 s connect limit of its own.
- Power source on Linux (`/sys/class/power_supply`) and Windows (`GetSystemPowerStatus`), last user input on Windows (`GetLastInputInfo`; the Windows build now links `user32`), local time from the operating system (`localtime_r`, `GetLocalTime`).
- `CPP/README.md`: how to build with the four dependencies offline (`FETCHCONTENT_SOURCE_DIR_*`) after checking them against the pins.

### Changed
- The shutdown drain also waits, within its grace, for a running idle eval; one that does not end in time is abandoned with the rest.

### Limits
- On macOS the power source is unknown, so with the default `never_on_battery: true` the C++ node is never idle there. The Windows calls are compiled for Windows (MinGW-w64, no warning) but have not run on Windows yet.

Full entry and test evidence: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - `workspace_diff` in the Go node's `fs-workspace` toolkit (1.4.0)

### Added
- `workspace_diff {snapshot_id?, path?, max_files?, diff?}` (read only): the files added, modified and deleted since a snapshot (the newest by default), with a unified diff of each text file. Line diffs in `toolkits/fs-workspace/diff.mjs` (Myers, bounded). Toolkit version 1.4.0, new pinned manifest digest; NODE-SPEC section 3.4 lists the tool.

Full entry and test evidence: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-12 - Idle-time self-training in the Rust node

### Added
- Rust node: the `self_training` block, the idle detector (`idle_ready`, `idle_blocked_by`), the capabilities summary, the refusal gate for `eval_job` / `train_job` and the `eval_job` worker, as in the Go, Python and TypeScript nodes (`src/selftrain.rs`, `src/selftrain_eval.rs`; NODE-SPEC 3.2 and 10). Off by default. Runs the 238 shared `self_training` cases (`tests/selftrain.rs`).
- `src/abortable.rs`: a small HTTP/1.1 client for the one streamed eval request, which another thread can stop at once (socket shutdown plus a 100 ms look at the stop flag); `Ollama::generate_stream` uses it.
- Power source on Linux (`/sys/class/power_supply`) and Windows (`GetSystemPowerStatus`), last user input on Windows (`GetLastInputInfo`), local time from the operating system (`localtime_r`, `GetLocalTime`).

### Changed
- `Node::drain` also waits, within the shutdown grace, for a background model load or a running idle eval to end.

### Limits
- On macOS the power source is unknown, so with the default `never_on_battery: true` the Rust node is never idle there. The Windows calls are type-checked for Windows but have not run on Windows yet.

Full entry and test evidence: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-11 - Idle-time self-training in the TypeScript node

### Added
- TypeScript node: the `self_training` block, the idle detector (`idle_ready`, `idle_blocked_by`), the capabilities summary, the refusal gate for `eval_job` / `train_job` and the `eval_job` worker, as in the Go and Python nodes (`src/selftrain.ts`, `src/selftrain_eval.ts`; NODE-SPEC 3.2 and 10). Off by default. Runs the 238 shared `self_training` cases (`test/selftrain.test.ts`, 39 tests).
- `Http.abortableLines` and `OllamaClient.generateStream`: a streamed request that can be destroyed from outside at any moment.

### Limits
- The power source is read on Linux only; on Windows and macOS it is unknown, so with the default `never_on_battery: true` the TypeScript node is never idle there.

## 2026-11-11 - Idle-time self-training in the Python node; shared vectors; two Go fixes

### Added
- Python node: the `self_training` block, the idle detector (`idle_ready`, `idle_blocked_by`), the capabilities summary, the refusal gate for `eval_job` / `train_job` and the `eval_job` worker, as in the Go node (`p2pnode/selftrain.py`, `p2pnode/selftrain_eval.py`; NODE-SPEC 3.2 and 10). Off by default.
- `spec/vectors.json` section `self_training` (238 cases) and the Go test `selftrain_vectors_test.go`; the Python tests are in `tests/test_selftrain.py`.

### Fixed
- Go node: a time window with a sign (`"+1:00-02:00"`) was accepted; each part must now be two ASCII digits.
- Go node: the battery of a wireless mouse or keyboard (`scope` = `Device` in `/sys/class/power_supply`) made a desktop report `on_battery`; it is ignored now.

### Changed
- Go node: every invalid `eval_job` body is answered with the message `invalid eval_job` (a bad task used to say `invalid eval_job task`); the code `invalid_argument` is unchanged.
- `spec/gen_vectors.py` writes the same `compression` strings on every Python build (the gzip header byte that names the writer's operating system is fixed).

Full entry and test evidence: [`../../docs/CHANGELOG.md`](../../docs/CHANGELOG.md).

## 2026-11-11 - Go node: workspace snapshots (`fs-workspace` 1.3.0)

### Added
- `workspace_snapshot`, `workspace_restore`, `workspace_snapshots`, `workspace_snapshot_drop` in the built-in toolkit: up to 4 full copies of a project copy's files in `.snap-<workspace id>` under the workspace root, verified (manifest digest and SHA-256 of every file) before a restore. Only for project copies (`prj-<id>`); the store is removed on drop, prune and after a new version is materialized. Guide: `docs/features/workspace-snapshots.md`.

### Changed
- Toolkit 1.2.0 to 1.3.0 with a new pinned manifest digest; `snapshots.mjs` is embedded in the binary. A gateway that does not know the new tools ignores them.

## 2026-11-11 - run_inference: optional `format`

### Added
- Go and Python nodes forward the optional `format` of `run_inference` (a JSON Schema object for the answer) to Ollama `/api/chat`. It is dropped, not an error, when it is not an object, larger than 16 KiB or nested deeper than 8 levels (CWE-400). NODE-SPEC section 4. The Rust, TypeScript and C++ nodes ignore the field.

## 2026-11-08 - Windows PC run of PR #44; Rust tests made host-independent

### Fixed
- Rust tests only: the integration tests no longer probe the host GPU (`P2P_NODE_GPU_PROBE=0`, as in the other nodes), the TLS path test uses a drive path on Windows, and the mTLS test server closes a refused handshake gracefully so Windows delivers the alert instead of a reset.

### Verification
- Owner's Windows 11 PC, head `3ed78e9`: `docker-p2p` passes with all five node images (233/0 each). Native Windows: Python 314 passed / 4 skipped, TypeScript 190 pass / 5 skipped, Go 84 pass with 4 failures that main `2feddea` has too (workspace and MCP host tests). Windows key file tests pass in Go, Rust, Python and TypeScript.
- Rust at `e400e2a` on the PC, without `P2P_NODE_GPU_PROBE`: integration 26, keyfile 5, tls 10, unit 28 pass.

## 2026-11-08 - Signed envelopes: one parser for all five nodes

### Fixed
- Replay cache keyed on the decoded nonce in Go, TypeScript, Rust and C++ (a re-cased nonce hex replayed a signed envelope before). Overflow-free TTL check in Go, Rust and C++. Strict envelope fields in every node: Go no longer reads a missing field as `""` or `0`; Python and TypeScript no longer turn strings or booleans into times. See [../../docs/features/node-command-envelopes.md](../../docs/features/node-command-envelopes.md).

### Added
- NODE-SPEC 3.1 parsing rules and 42 `envelope_cases` vectors.

### Verification
- Python 428 passed / 5 skipped; TypeScript 189 pass / 4 skipped; Go `-race` ok; Rust unit 26, keyfile 6, tls 10, integration 25, clippy clean on both targets; C++ 53/53 and 59/59.

## 2026-11-08 - Identity key file: owner-only in every node

### Added
- NODE-SPEC 2.1 in the Go, Rust, Python and TypeScript nodes, matching C++: the key is created owner-only (POSIX `O_CREAT|O_EXCL|O_NOFOLLOW` 0600; Windows `CREATE_NEW` with a protected owner-and-SYSTEM DACL), loaded through one fd or handle that refuses links, directories and FIFOs, tightened with a warning when this account owns an unsafe file and refused otherwise. New modules `p2pnode/keyfile.py`, `internal/node/keyfile*.go`, `src/keyfile.rs`, `src/keyfile.ts`. See [../../docs/features/node-key-file.md](../../docs/features/node-key-file.md).

### Changed
- Rust: `libc` 0.2.191 is a direct Unix dependency (already in the lockfile).

### Verification
- Python: 386 passed, 5 skipped.
- TypeScript: 147 pass, 4 skipped.
- Go: `-race` ok; Windows vet and test build ok; darwin build ok.
- Rust: unit 25, keyfile 6, tls 10, integration 25; clippy clean on both targets; `cargo audit` clean.
- Windows tests: built, run on the PC with PR #44.

## 2026-11-08 - Lifecycle: graceful shutdown, cancellation, retry and reconnect

### Added
- NODE-SPEC 11 in all five nodes:
  - jittered reconnect backoff (1 s doubling to 60 s);
  - at most 3 attempts for terminal events and command results (0.5 s, then 1 s; only after a network error, 429 or 5xx; never during shutdown);
  - cancellation checked before the Ollama call;
  - a bounded graceful shutdown that ends running jobs with `unavailable` and exits within 5 s.
- New `backoff` vectors. See [../../docs/features/node-lifecycle.md](../../docs/features/node-lifecycle.md).

### Verification
- Python: 379 passed, 2 skipped.
- TypeScript: 140 pass, 1 skipped.
- Go: `-race` ok; Windows vet and darwin build ok.
- Rust: unit 25, integration 25, tls 10; clippy clean on both targets.
- C++: 52/52 and 58/58.

## 2026-11-08 - Resource admission: refuse gateway overcommit

### Added
- NODE-SPEC 4 "Resource admission" and 8.2 "RAM use" in all five nodes: `load_model` is refused as `overloaded` on a busy machine and as `insufficient_memory` when the model can't fit in free RAM plus live free VRAM; `run_inference` `overloaded` also covers RAM. New config `max_ram_util_pct` (1-100, default 95). New vectors: 20 `policy` cases and the `meminfo` key. See [../../docs/features/node-resource-admission.md](../../docs/features/node-resource-admission.md).

### Verification
- Python 342 passed / 2 skipped; TypeScript 133 pass / 1 skip; Go ok (Windows vet, darwin build); Rust unit 23, integration 21, tls 10, clippy clean on both targets; C++ 46/46 and 52/52.

## 2026-11-08 - Rust: gateway CA file, client certificate (mTLS) and pin

### Added
- Rust `tls{ca_file, client_cert_file, client_key_file, pin_sha256}` with the same meaning as the other nodes (`src/tls.rs`, rustls). `tests/tls.rs`: 10 tests against a local rustls gateway with certificates generated per run. See [../../docs/features/node-gateway-tls.md](../../docs/features/node-gateway-tls.md).

### Changed
- The Rust config loader accepts `tls.*` (it rejected it) and validates it as the Go node does. Rust HTTP clients never follow redirects, and a 3xx is an error.

### Verification
- Rust `cargo test` unit 20, integration 20, tls 10; clippy `-D warnings` clean (Linux and Windows targets); `cargo audit` no findings.

## 2026-11-08 - Rust and C++: full `/status` with a GPU list

### Changed
- Rust node `GET /status` now returns every NODE-SPEC section 9 key (`peer_id`, `mode`, `registered`, `version`, `loaded`, `hardware`, `counters`, `active_jobs`) instead of only `peer_id`, `mode` and `version`. It serves the snapshot from the last heartbeat cycle, so a local client cannot make the node query Ollama on every request.
- C++ node `GET /status` now includes `hardware` (it was removed before sending).
- Rust and C++ report `hardware.gpus` as a list of `{vendor, model, vram_gb, backend}` instead of a count, like the Go, Python and TypeScript nodes. A `hardware.gpus[].model` override in `node.json` is now kept (it was dropped).
- NODE-SPEC section 9 lists the status keys and the GPU object shape.

### Fixed
- Rust status server: reads the request until the end of its headers (up to 1 KiB, 2 s timeout). It used to act on whatever arrived in the first TCP segment, so a request split over two segments could get a 404.

### Verification
- Rust `cargo test` unit 20, integration 19, clippy `-D warnings` clean (Linux and Windows targets); C++ `p2pnode_tests` 42/42 without TLS, 48/48 with OpenSSL.

## 2026-11-08 - Output-token cap (`max_output_tokens`) in all five nodes

### Added
- Config `max_output_tokens` (1-1048576, default 4096), NODE-SPEC section 7 "Output-token cap", 17 shared vectors (`spec/vectors.json`, key `max_tokens`), and vector, config and integration tests in every language. See [../../docs/features/node-output-token-cap.md](../../docs/features/node-output-token-cap.md).

### Changed
- `num_predict` is always sent to Ollama (`min(options.max_tokens, max_output_tokens)`); invalid `max_tokens` values fail the job with `invalid_argument` before Ollama is called; the stream is cut at the cap if the backend ignores `num_predict`.

### Fixed
- Rust node: `cargo clippy --all-targets -- -D warnings` is clean again on Rust 1.97 (four `map_or` calls, one `sort_by`, `base64_decode` now returns `base64::DecodeError` instead of `()`, one unused test import). It had stopped `scripts/lint-all.sh` before the C++, Python, web and protocol checks.

### Verification
- Python `pytest` 287 passed / 2 skipped, TypeScript `npm test` 78 pass / 0 fail, Go `go test ./...` ok, Rust `cargo test` ok (unit 20, integration 18), C++ `p2pnode_tests` 41/41 without TLS and 47/47 with OpenSSL (built by hand with g++).

## 2026-11-08 - Windows nodes: real CPU utilisation; owner-only C++ identity key

### Added
- NODE-SPEC section 8.1 and 8 shared vectors (`spec/vectors.json`, key `cpu_util_windows`). On Windows all five nodes now report real CPU utilisation from two `GetSystemTimes` samples at least 1 s apart (TypeScript: `os.cpus()`), so `max_cpu_util_pct` can refuse work on a busy Windows machine. Before, every node reported 0 on Windows. See [../../docs/features/node-windows-hardening.md](../../docs/features/node-windows-hardening.md).
- C++ node on Windows: the identity key file is created with a protected owner-only DACL (node account + SYSTEM) using `CREATE_NEW`. On load, reparse points are refused, and an unsafe DACL is tightened (if this account owns the file) or refused. The Windows build now links `advapi32`.
- Windows-only live tests: Go `TestWindowsCPUUtilLive`, Rust `windows_cpu_util_live`, C++ `windows_cpu_util_live` and three `windows_identity_key_file_*` tests; Python and TypeScript Windows branches covered by sampler and vector tests.

### Changed
- The C++ integration tests set `P2P_NODE_GPU_PROBE=0` themselves. `register_and_capabilities` failed on a Windows PC with a graphics card because the real GPU changed the recommended models.

### Verification
- Linux: Python 179 passed, 2 skipped; TypeScript 75/0; Go and Rust suites ok; C++ 38/38 (g++, no-TLS build).
- Windows 11 PC (the owner's), cross-built with MinGW-w64 and Go/Rust cross-compilers. C++ `p2pnode_tests.exe` 39/39, including the ACL tests and the full integration suite. Go `node_test.exe` PASS (all tests). TypeScript `node --test` 75 pass, 0 fail, 1 skipped (unit + integration). Live "every core busy" readings: Go 98.2 %, Rust 100 %, C++ 99.6 %, Python 30.4 %, TypeScript 23.9 %. All were 0 before.

## 2026-11-08 - `ollama_url` SSRF policy in all five nodes

### Added
- NODE-SPEC section 10.1 and 94 shared conformance vectors (`spec/vectors.json`, key `ollama_url`): a strict URL grammar checked at start, and a check of every resolved address at connect time. Metadata, link-local, unspecified, multicast and reserved addresses are always refused; loopback and private ranges are allowed; any other (public) address needs the new `ollama_allow_remote: true` **and** `https://`. Implemented in Python (`netpolicy.py`), TypeScript (`netpolicy.ts`), Go (`netpolicy.go`), Rust (`netpolicy.rs`) and C++ (`netpolicy.cpp`), each with vector tests and a DNS-rebinding test. See [../../docs/features/node-ollama-url-policy.md](../../docs/features/node-ollama-url-policy.md).
- Config key `ollama_allow_remote` (bool, default `false`) in all five nodes, `spec/node.example.json` and the Python GUI.

### Changed
- The Python and TypeScript nodes now validate `ollama_url` at all (before, any string was accepted).
- C++ `HttpClient` takes an optional address policy; with it, each request resolves the host, picks an allowed address and pins httplib to it with a fresh client (thread-safe).

### Verification
- Python `pytest` 170 passed (+ ~98 new parametrised cases), TypeScript `npm test` 73/0, Go `go test ./...` ok, Rust `cargo test` ok, C++ `p2pnode_tests` 37/37 without TLS and 43/43 with OpenSSL (built by hand with g++ and the pinned httplib 0.62.0 header, hash checked; CMake FetchContent cannot download in the cloud sandbox).

## 2026-11-08
### Added
- Windows installer recipe (`Python/packaging/windows/`): hash-pinned build requirements, PyInstaller one-folder build of `p2p-node-manager.exe` (windowed) and `p2pnode.exe` (console), Inno Setup per-user installer, `build.ps1` with optional Authenticode signing, CycloneDX SBOM, notices and SHA-256 checksums. Node Manager: `--log-file` (default without a console: `<config folder>/logs/manager.log`), hidden console for the node on Windows, sibling `p2pnode.exe` in a frozen build, SIGTERM/SIGBREAK stop the node, message box when already running. Details: [`../../docs/features/node-windows-installer.md`](../../docs/features/node-windows-installer.md).
- Go node: workspace tools (`workspace_tool`, feature `tools_v1`, config `mcp_host`, NODE-SPEC section 3.4). The built-in `fs-workspace` MCP toolkit (list, stat, read, search, write, mkdir, move, delete; plain Node.js, no npm packages, embedded in the binary) runs in a supervised child process under the Node.js permission model with a pinned tool manifest. It is off by default. Guide: `docs/features/node-workspace-tools.md` in the repository root.
- Go node: `workspace_delta` (feature `delta_v1`, NODE-SPEC section 3.4) sends the changes made to a workspace-sync copy back to the gateway: new and changed files are uploaded with their SHA-256 and path to `POST /v1/node/files`, deleted ones are listed, and the answer carries the digest of the whole tree. The walk never follows links and refuses names that cannot be sent; the copy itself is not changed.
- Go node: `workspace_prune` (feature `prune_v1`, NODE-SPEC section 3.4) deletes the workspace-sync copies its gateway no longer lists, after validating the whole list; other workspaces are never touched.
- Go node: `workspace_materialize` and `workspace_drop` (NODE-SPEC section 3.4) build or delete an exact copy of a gateway project's workspace under `workspace_root`, with every path re-checked, every file's size and SHA-256 verified, reuse of unchanged files and an all-or-nothing swap. Capabilities add `workspace` (`features: ["sync_v1"]` and limits). Guide: `docs/features/node-workspace-sync.md` in the repository root.
- Node Manager control: start/stop of the node (bundled Python node or `--node-exe`), node log, settings form (allow-listed, node-validated, atomic writes), enrollment token stored owner-only, optional tray icon (`--tray`, `requirements-gui.txt`). 49 tests in `Python/tests/test_manager_control.py`.
- Node Manager (`Python/p2pmanager`): read-only local dashboard for a node of any language, over the loopback status server. `python -m p2pmanager --config node.json`. 39 tests in `Python/tests/test_manager.py`. Details: [`../../docs/features/node-manager.md`](../../docs/features/node-manager.md).

### Changed
- Go node: every `workspace_*` and `archive_*` command now passes the `WORKSPACE` policy decision (mode not `DISABLED`, trusted gateway, origin allowed by the mode) before it runs; before, they skipped policy.

## 2026-11-02
### Fixed
- C++ node: the identity key file was created with the process umask (often 0644, readable by every local user). It is now created 0600 with `O_EXCL` (a planted symlink is never followed) and fsynced. On load it is checked with `fstat`: it must be a regular file with 64 hex characters, a group/other-accessible file owned by this user is tightened to 0600 with a warning, and one owned by another user is refused. The seed and the signing key are wiped from memory after use. Three new unit tests (37/37 with TLS, 31/31 without).
- Rust, C++, Python and TypeScript node integration tests set `max_cpu_util_pct: 100` so a busy CI runner's real `/proc/loadavg` no longer trips the overload policy (same fix the Go node tests got on 2026-11-01). Test-only; node defaults and the policy are unchanged.

## 2026-11-01
### Added
- Node spec, conformance vectors, and complete node implementations in Python, TypeScript, Go, Rust, C++ (registration, signed-command loop, policy, model manager, Ollama client, compression, status server) with unit + mock-gateway integration tests.
- Per-language READMEs, universal README with parity matrix, docs, tkinter config GUI.
### Removed
- Legacy Python `src/*` stubs and the old C++ data-plane README/.env.example.
