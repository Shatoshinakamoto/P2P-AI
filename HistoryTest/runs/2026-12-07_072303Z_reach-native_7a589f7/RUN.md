# 2026-12-07_072303Z_reach-native_7a589f7 — Native reach after merging main (M4, P11): Go node + gateway suites, desktop builtin tests

- **Date (UTC) / duration:** 2026-12-07T07:23:03Z / 212.5 s
- **Requested by / task or thread:** W5 thread: extend network reach without port forwarding
- **Commit / branch / PR:** 7a589f7d3fe08aebdbf70b180b2c91f6c896802a / claude/project-thread-1k8n99
- **Area / components under test:** reach-native (integration test)
- **Machine:** cloud container

## What was tested and why

Re-run of the native reach (ADR-026 phase 6) checks on the merge of origin/main (ADR-039 M4 #665, P11 #666, NR-15) into the branch, so the merged tree is what is verified before the PR merges.

## How it was run

bash run.sh <repo> (artifacts/run.sh), the same script as run 2026-12-07_071715Z_reach-native_dc8f86f.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 212.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash HistoryTest/runs/<this run>/artifacts/run.sh .

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_072303Z_reach-native_7a589f7`
