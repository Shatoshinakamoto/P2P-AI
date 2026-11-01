# Node GUI plan

## Phase 1 (done): minimal config GUI
`Python/gui/worker_gui.py` (tkinter) edits `node.json`. Syntax-checked only; not launched in a display session.

## Phase 2: status dashboard
Read-only view over the loopback `/status` and `/healthz` endpoints every node exposes (peer id, registered, loaded models, counters, active jobs). Works with any language implementation since the endpoints are part of the spec.

## Phase 3: cross-platform app
A tray app (Tauri or Electron) that: generates the identity key and shows the peer id; config form with validation matching the spec; start/stop of the bundled node binary; hardware panel and model recommendation (`--print-capabilities`); policy toggles (mode, allowlist, limits); log viewer. Security: bind nothing beyond loopback, never display key material, store config with user-only permissions.
