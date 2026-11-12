# 2026-11-12_120154Z_volunteer-compare_d8783f5 — Layout comparison after the departed-node fix

- **Date (UTC) / duration:** 2026-11-12T12:01:54Z / 193.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** d8783f564669d618e1cab2dcab334d6e04048fcf / #385
- **Area / components under test:** volunteer-compare (e2e test)
- **Machine:** cloud container

## What was tested and why

Repeat of the comparison (A, B, C in one run, sharing the separate gateway for A and B) to check that layout B no longer gets 502 answers after layout A's node leaves, and to keep the instant pickup numbers.

## How it was run

projects/input/prebuild_cloud.sh (images from this commit; the CA bundle as a BuildKit secret, in no layer), then scripts/volunteer_compare.sh --replace --seq 20 --duration 20 (mock Ollama, 8 client threads, 5 code jobs).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 193.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d8783f564669` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `projects/input/run_go_suites.sh`: test project as it was given to the test
- `results/cmp4_out/A.json`: result file
- `results/cmp4_out/B.json`: result file
- `results/cmp4_out/C.json`: result file
- `results/cmp4_out/compare.md`: result file
- `results/cmp4_out/isolation.json`: result file
- `results/cmp4_out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_120154Z_volunteer-compare_d8783f5`
