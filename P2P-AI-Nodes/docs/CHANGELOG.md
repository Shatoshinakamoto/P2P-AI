# Changelog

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
- Node Manager control: start/stop of the node (bundled Python node or `--node-exe`), node log, settings form (allow-listed, node-validated, atomic writes), enrollment token stored owner-only, optional tray icon (`--tray`, `requirements-gui.txt`). 49 tests in `Python/tests/test_manager_control.py`.
- Node Manager (`Python/p2pmanager`): read-only local dashboard for a node of any language, over the loopback status server. `python -m p2pmanager --config node.json`. 39 tests in `Python/tests/test_manager.py`. Details: [`../../docs/features/node-manager.md`](../../docs/features/node-manager.md).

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
