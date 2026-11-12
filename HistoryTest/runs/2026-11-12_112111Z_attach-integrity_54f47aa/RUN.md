# 2026-11-12_112111Z_attach-integrity_54f47aa — Attached-node answer check, per-peer rate bucket, node event retry and last-token fixes: gateway, Go, Python and TypeScr

- **Date (UTC) / duration:** 2026-11-12T11:21:11Z / 282.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 54f47aa38403e0888531cbaaf3a94b63d4ad6ee6 / claude/project-thread-zbymsc
- **Area / components under test:** attach-integrity (unit test)
- **Machine:** cloud container

## What was tested and why

Rerun of 2026-11-12_111656Z_attach-integrity_68f4b66, which failed on the flaky TestSelfTrainingWrongAnswersScoreZero (fixed in this commit). Verifies the fix for chats returned as 200 with missing text: the gateway's answer check (TestAttachedAnswerChecked, TestAttachedStreamWithLostTokenEndsInError, TestTokenEventsMatch), the per-peer rate bucket (TestAttachedPeerHasItsOwnRateBucket), the Go node's token_events and 429 retry (TestSendWithRetryIfOnly429, TestInferenceCompressedWithFiles), the Python and TypeScript nodes' last tokens, and every existing test of the four modules.

## How it was run

projects/input/run_suites.sh: Go 1.27.4; go vet for Linux and Windows on the gateway and the Go node; gateway go test ./... -race -count=1; Go node go test ./... -count=1; govulncheck on both; Python node pytest 8.4.2 in a venv with requirements.txt (P2P_NODE_GPU_PROBE=0); TypeScript node npm test after npm ci from package-lock.json.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 7 (packages); exit code 0; duration 282.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `54f47aa38403` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/run_suites.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_112111Z_attach-integrity_54f47aa`
