# 2026-11-12_111656Z_attach-integrity_68f4b66 — Attached-node answer check, per-peer rate bucket, node event retry and last-token fixes: gateway, Go, Python and TypeScr

- **Date (UTC) / duration:** 2026-11-12T11:16:56Z / 127.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 68f4b6650861232cccd168e5295d09e657a4e8a5 / claude/project-thread-zbymsc
- **Area / components under test:** attach-integrity (unit test)
- **Machine:** cloud container

## What was tested and why

The comparison runs found chats returned as 200 with no text when the per-IP limit refused a node's token events. This verifies the fix: the gateway checks each answer against result_sha256 and token_events (new tests: TestAttachedAnswerChecked, TestAttachedStreamWithLostTokenEndsInError, TestTokenEventsMatch, TestAttachedPeerHasItsOwnRateBucket), the Go node's token_events and 429 retry (TestSendWithRetryIfOnly429, TestInferenceCompressedWithFiles), and the Python and TypeScript nodes' last tokens (tests/test_executor_flush.py, unit test 'last tokens are sent ...'), plus every existing test of the four touched modules.

## How it was run

projects/input/run_suites.sh: Go 1.27.4; go vet for Linux and Windows on the gateway and the Go node; gateway go test ./... -race -count=1; Go node go test ./... -count=1; govulncheck on both; Python node pytest 8.4.2 in a venv with requirements.txt (P2P_NODE_GPU_PROBE=0); TypeScript node npm test after npm ci from package-lock.json.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (tests); exit code 1; duration 127.2 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `68f4b6650861` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/run_suites.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_111656Z_attach-integrity_68f4b66`
