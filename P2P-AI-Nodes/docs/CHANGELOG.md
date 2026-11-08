# Changelog

## 2026-11-08
### Added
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
