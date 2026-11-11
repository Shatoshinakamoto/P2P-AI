# 2026-11-11_141441Z_gateway_ef1aecc — Go gateway: full test suite after merging main into the S2c branch

- **Date (UTC) / duration:** 2026-11-11T14:14:41Z / 83.7 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** ef1aecc6e4c3ff7755d5a55c57f24a7e9f37d225 / claude/project-thread-wray30
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Same suite as run 2026-11-11_140944Z_gateway_200aa36, repeated on the merge of origin/main into the branch, to show idle evaluation jobs and the rest of the gateway still pass together.

## How it was run

go test ./... -race -count=1 in P2P-AI-Gateways/Go on a cloud Linux container; the package's fake node over loopback.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 83.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test ./... -race -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_141441Z_gateway_ef1aecc`
