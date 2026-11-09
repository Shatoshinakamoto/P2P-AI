# Node GUI plan

## Phase 1 (done): minimal config GUI
`Python/gui/worker_gui.py` (tkinter) edits `node.json`. Syntax-checked only; not launched in a display session.

## Phase 2 (done 2026-11-08): status dashboard
`Python/p2pmanager` (Node Manager): read-only page served on loopback over the `/status` and `/healthz` endpoints every node exposes (peer id, registered, mode, loaded models, hardware, counters, active jobs) plus a redacted view of `node.json`. Works with any language implementation since the endpoints are part of the spec. One-time sign-in link, Host check, strict CSP. Docs: [`../../docs/features/node-manager.md`](../../docs/features/node-manager.md).

## Phase 3: cross-platform app (tray, start/stop, settings, log done 2026-11-08; Windows installer added 2026-11-08, macOS/Linux packages and auto-update next)
A tray app built on the Node Manager (Python standard library + browser page; Tauri/Electron dropped on 2026-11-08 because they need extra toolchains on the build machine) that: generates the identity key and shows the peer id; config form with validation matching the spec; start/stop of the bundled node binary; hardware panel and model recommendation (`--print-capabilities`); policy toggles (mode, allowlist, limits); log viewer. Security: bind nothing beyond loopback, never display key material, store config with user-only permissions.

Windows installer: `Python/packaging/windows/` (PyInstaller one-folder build of `p2p-node-manager.exe` and `p2pnode.exe`, Inno Setup per-user installer, hash-pinned build requirements, optional Authenticode, CycloneDX SBOM, SHA-256 checksums). Docs: [`../../docs/features/node-windows-installer.md`](../../docs/features/node-windows-installer.md).
