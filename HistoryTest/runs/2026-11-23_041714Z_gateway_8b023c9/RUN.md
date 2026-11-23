# 2026-11-23_041714Z_gateway_8b023c9 — PC full Go gateway suite, third run: pass (git_commit, replicas phase 1, rerun_failures, format_check)

- **Date (UTC) / duration:** 2026-11-23T04:17:14Z / not recorded
- **Requested by / task or thread:** roadmap rank 5/6 thread
- **Commit / branch / PR:** 8b023c9f / claude/project-thread-2jylpu (PR 626)
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run on the PC at the PR head after the read-only-node fix.

## How it was run

D:\p2p-ai-ci\run-gc3.cmd: shallow clone at 8b023c9f, go test -count=1 ./... in P2P-AI-Gateways/Go, then the new tests again with -v. Hidden window.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All 5 packages with tests pass (internal/gateway 185.7 s). Focused: 9 pass, 3 skip on this PC (no gofmt/rustfmt/clang-format in PATH for the real-tool format test, no python for the real rerun test, no P2P_TEST_REDIS_URL; the real-Redis test passed in the cloud run 2026-11-23_034334Z_gateway_11b3f9b). TestPatchHunksApplyWithGit applied 150 random diffs with the PC's git 2.56.

passed 9, failed 0, skipped 3.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

run D:\p2p-ai-ci\run-gc3.cmd on the PC

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gc3-summary.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_041714Z_gateway_8b023c9`
