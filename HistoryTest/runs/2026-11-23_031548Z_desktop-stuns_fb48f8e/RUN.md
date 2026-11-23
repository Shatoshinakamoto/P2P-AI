# 2026-11-23_031548Z_desktop-stuns_fb48f8e — Desktop app: master's signed P2P-AI-Stuns list (ADR-032 phase 5)

- **Date (UTC) / duration:** 2026-11-23T03:15:48Z / not recorded
- **Requested by / task or thread:** Plan master gateway and STUN opt-out
- **Commit / branch / PR:** fb48f8e58e332410557239c36ddcfe324f8fcb25 (plus uncommitted changes) / claude/project-thread-o1gemy
- **Area / components under test:** desktop-stuns (integration test)
- **Machine:** cloud container

## What was tested and why

The desktop core's new master_list (fetch and verify the master registry's signed /v1/stuns), the master_stuns shell command, the Connectivity page's P2P-AI-Stuns row and the Setup page's Use P2P-AI-Stuns button.

## How it was run

Cloud container. Desktop core: cargo test (all tests, incl. master_list unit tests and tests/master_list_vectors.rs with lists signed by the P2P-AI-Private registry's own signer, tests/data/master/make_vectors.mjs), clippy --all-targets, fmt --check. Live: a local master registry (P2P-AI-Private main, REGISTRY_ALLOW_PRIVATE=1 dev-only, TEST root and online keys made with keytool) on 127.0.0.1:18787 and p2preach stuns registering itself on 127.0.0.1:34780; then cargo test --test master_stuns_live -- --ignored. App: tsc, node --test model/view tests, vite build, tests/ui-smoke.mjs in headless Chromium (mocked IPC). The Tauri shell cannot compile in this cloud (no GTK/webkit2gtk); its change is small and is checked by the PC run. Dependency: osv.dev query for ring 0.17.14. Checkout paths in logs are shown as <repo>/.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Core 111 passed, 0 failed (17 test binaries; ignored live tests excluded), clippy 0 warnings, fmt clean. Vectors: registry-signed list verifies (also odd strings and a second root key); tampered list bad_sig, other root bad_cert, gateways list wrong_kind, duplicate keys malformed, expired/future list and expired certificate refused. Live: state ok with the self-registered server, other root -> error with nothing shown, opted out -> nothing fetched, clock two hours behind -> refused. App: tsc ok, 19 view/model tests pass, UI smoke 72 passed 0 failed (new: Use P2P-AI-Stuns fills the field; Connectivity lists servers with Project/Volunteer badges, hostile host stays text). osv.dev: no advisory for ring 0.17.14.

passed 203, failed 0, skipped not counted.

## Failures and analysis

Not run here: the Tauri shell build (needs the PC) and cargo audit (not installed).

## Verdict: pass

No reason recorded.

## How to reproduce

cd P2P-AI-Desktop/core && cargo test; live: see the header of core/tests/master_stuns_live.rs; cd ../app && npm run build && node tests/ui-smoke.mjs

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/connectivity-light.png`: other evidence
- `artifacts/setup-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/app-build.log`: log of the run
- `logs/app-check-and-tests.log`: log of the run
- `logs/core-clippy.log`: log of the run
- `logs/core-fmt.log`: log of the run
- `logs/core-tests.log`: log of the run
- `logs/live-p2preach-stuns.log`: log of the run
- `logs/master-list-vectors.log`: log of the run
- `logs/master-stuns-live.log`: log of the run
- `logs/osv-ring.txt`: log of the run
- `logs/ui-smoke.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_031548Z_desktop-stuns_fb48f8e`
