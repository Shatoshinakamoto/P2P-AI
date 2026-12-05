# 2026-12-05_143130Z_security-scan_7521cce — Full dependency, secret and hidden-character scan (security audit 2026-12-05)

- **Date (UTC) / duration:** 2026-12-05T14:31:30Z / not recorded
- **Requested by / task or thread:** Finish open roadmap goals across repos (audit fork)
- **Commit / branch / PR:** 7521cceaa3ee5ea74d356ea707a2cf241fd5ce41 (plus uncommitted changes) / not recorded
- **Area / components under test:** security-scan (scan test)
- **Machine:** cloud container

## What was tested and why

Repository-wide security audit: every Cargo.lock (cargo-audit), Go binaries (govulncheck binary mode), every package-lock.json (npm audit --omit=dev), every requirements file (pip-audit), gitleaks over the tree and the P2P-AI-Private-main.zip contents, and a bidi/zero-width character scan. Report: docs/security/audit-2026-12-05.md.

## How it was run

Fresh clone at 7521cce in a cloud container; tools and versions in results/tools.txt; JSON outputs in results/. Gitleaks output is redacted and paths are relative.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

cargo-audit: 4 lockfiles; winbox-codex 17 vulnerabilities (hickory-proto/hickory-resolver 0.25.2 via Codex rama-dns, Windows-only, no fix in 0.25: open AUD-P2P-07); desktop app tauri tree: unmaintained/unsound warnings only (AUD-P2P-08). govulncheck: 14 binaries, 13 clean, the Go client binary had 10 stdlib advisories from Go 1.27.0 (fixed by the toolchain pin, AUD-P2P-01; after-fix scan clean). npm audit: 15 lockfiles, 14 clean; deploy/desktop-commander 11 (1 critical, 4 high, 6 moderate) -> after fix 8 (2 high zod accepted risk, 6 moderate glob chain) (AUD-P2P-02/03). pip-audit: 4 pinned files clean, deploy/requirements hashed files clean, 1 dev file unpinned (AUD-P2P-09). gitleaks: 48 hits, all reviewed as test fixtures, placeholders or REDACTED history examples; zip: 1 hit, a test fixture. Hidden characters: 11 files -> 3 (cosmetic BOMs, AUD-P2P-10).

passed 34, failed 3, skipped not counted.

## Failures and analysis

Open findings remain (see the report); none is a confirmed exploitable secret.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `7521cceaa3ee` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/pack_P2P-AI/cargo_P2P-AI__P2P-AI-Desktop_app_src-tauri_Cargo_lock.json`: result file
- `results/pack_P2P-AI/cargo_P2P-AI__P2P-AI-Desktop_core_Cargo_lock.json`: result file
- `results/pack_P2P-AI/cargo_P2P-AI__P2P-AI-Nodes_Rust_Cargo_lock.json`: result file
- `results/pack_P2P-AI/cargo_P2P-AI__P2P-AI-Nodes_winbox-codex_Cargo_lock.json`: result file
- `results/pack_P2P-AI/gitleaks_P2P-AI-Private-main-zip.json`: result file
- `results/pack_P2P-AI/gitleaks_P2P-AI.json`: result file
- `results/pack_P2P-AI/govuln_binaries.txt`: result file
- `results/pack_P2P-AI/govuln_p2pai_client_AFTER_FIX.txt`: result file
- `results/pack_P2P-AI/hidden_P2P-AI.txt`: result file
- `results/pack_P2P-AI/npm_P2P-AI___P2P-AI-Clients_TypeScript.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___P2P-AI-Desktop_app.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___P2P-AI-Nodes_Go_internal_node_toolkits_fs-workspace.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___P2P-AI-Nodes_TypeScript.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___P2P-AI-Web_TypeScript.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___decentralized_directory.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___decentralized_gateway-core.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___decentralized_gateway.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___decentralized_protocol.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___decentralized_web.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___deploy_desktop-commander.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___deploy_universal-tools.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___protocol_control.json`: result file
- `results/pack_P2P-AI/npm_P2P-AI___site_tools.json`: result file
- `results/pack_P2P-AI/npm_deploy_desktop-commander_AFTER_FIX.json`: result file
- `results/pack_P2P-AI/pip_P2P-AI_P2P-AI-Clients_Python_requirements_txt.json`: result file
- `results/pack_P2P-AI/pip_P2P-AI_P2P-AI-Nodes_Python_packaging_windows_requirements-build_txt.json`: result file
- `results/pack_P2P-AI/pip_P2P-AI_P2P-AI-Nodes_Python_requirements-gui_txt.json`: result file
- `results/pack_P2P-AI/pip_P2P-AI_P2P-AI-Nodes_Python_requirements-punch_txt.json`: result file
- `results/pack_P2P-AI/tools.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_143130Z_security-scan_7521cce`
