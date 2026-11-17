# 2026-11-17_084533Z_local-ci_c32d57f — local_ci.py dry-run pass on the real P2P-AI-IDE repo (main + open PR), no statuses posted

- **Date (UTC) / duration:** 2026-11-17T08:45:33Z / 69.1 s
- **Requested by / task or thread:** Restore automatic checks without Actions minutes
- **Commit / branch / PR:** c32d57f05533bf03e0d10eb8d9d352bfcf08069b (plus uncommitted changes) / not recorded
- **Area / components under test:** local-ci (integration test)
- **Machine:** cloud container

## What was tested and why

Real gh API reads, real git fetch of refs/heads/main and refs/pull/N/head over https with gh credentials, and the four IDE checks (core, shell, webview, supply-chain) on Linux. --dry-run so no status reaches GitHub.

## How it was run

python3 scripts/local_ci.py once --repo Shatoshinakamoto/P2P-AI-IDE --dry-run --max 2. Expected failure: the shell check needs WebKitGTK dev libraries, which this cloud image lacks (the PC runs it on Windows).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 69.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c32d57f05533` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/local-ci.log`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084533Z_local-ci_c32d57f`
