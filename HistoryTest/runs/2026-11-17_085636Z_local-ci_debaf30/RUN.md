# 2026-11-17_085636Z_local-ci_debaf30 — local-ci first scheduled passes on the Windows PC (10 commits, 3 repos)

- **Date (UTC) / duration:** 2026-11-17T08:56:36Z / not recorded
- **Requested by / task or thread:** Restore automatic checks without Actions minutes
- **Commit / branch / PR:** debaf30 / not recorded
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

First real passes of the scheduled checker: statuses posted for main and open PRs of P2P-AI, P2P-AI-IDE, TandemForge.

## How it was run

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `D:\p2p-ai-ci\local-ci\runs` on 2026-11-17T12:45:59Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

# local-ci first passes on the owner's Windows PC (2026-11-17 08:56Z-09:57Z)

Collected 2026-11-17 12:45Z from D:\p2p-ai-ci\local-ci\runs\*\summary.json and the check logs (source path on the PC).
Runner: P2P-AI main debaf30 (contains PR #557, local_ci.py as merged). Scheduled task every 15 min; passes at :09/:24/:39/:54 ran until 12:39Z with no new commits after 09:57Z.

| Repo / commit | Summary | Checks |
|---|---|---|
| P2P-AI main b683a05 | failure | test-all FAIL (Gateway Go: internal/accounts TestStoreFiles "data must be owner-only (chmod 700)" on Windows), desktop ok, volunteer-setup-ps1 ok, scripts ok |
| P2P-AI PR #559 a60f85b | failure | test-all ERROR-ish: venv step, P2P-AI-Gateways/Python/requirements.txt not in that branch (checker fix: skip missing requirement files) |
| P2P-AI-IDE main 15a83f8 | success | core, shell, webview, supply-chain all ok |
| TandemForge main 9174f96 | failure | rust FAIL cargo fmt --check (apps/desktop/src-tauri/src/lib.rs:341,356); frontend FAIL npm audit: 8 vulnerabilities (1 moderate, 7 high) in @typescript-eslint 6.16-7.5 chain; python FAIL collection: tests/test_hostrun_{runner,sessions,workspace}.py use socketserver.UnixStreamServer (not on Windows) |
| P2P-AI main a9e29f4 | failure | test-all FAIL (same TestStoreFiles), others ok |
| P2P-AI PR #569 fa886fa | failure | test-all FAIL (same TestStoreFiles), others ok |
| P2P-AI PR #564 8f50853 | failure | test-all FAIL at Gateway conformance "Rust gateway not built" (checker bug: CARGO_TARGET_DIR moved the binary; fixed, now opt-in), scripts exit 5 (branch predates test_local_ci.py; fixed with if_file) |
| P2P-AI PR #563 366d9b0 | failure | test-all FAIL at Gateway conformance (same checker bug) |
| P2P-AI-IDE main ee682ba | success | 4 of 4 |
| P2P-AI-IDE PR #6 88abcce | success | 4 of 4 |

Statuses were posted to GitHub for every commit above (checked with gh api .../commits/<sha>/status).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `debaf30` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085636Z_local-ci_debaf30`
