# 2026-11-12_154734Z_compose-test_9bd77b5 — compose-test safeguards: each removed safeguard is caught (second run)

- **Date (UTC) / duration:** 2026-11-12T15:47:34Z / 558.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 9bd77b5402ece27dd2d58b2a8caa058b588c93cd / claude/project-thread-zbymsc
- **Area / components under test:** compose-test (unit test)
- **Machine:** cloud container

## What was tested and why

The mutation check again after adding TestComposeRunnerRechecksTheSwitches and fixing the 'node message' mutant: ten safeguards of compose_up_test removed one at a time in a throw-away copy of the commit (Auto-approve hold, broker network none, usable engine, node trust level, one test per node, the off-by-default gate, the exec policy and the switch in the runner, only the sanitized document sent, the node's message replaced); the tests that guard each one must fail.

## How it was run

A scratch script (steps in NOTES.md of the first mutation run, 153723Z): per mutant, git archive HEAD into a temp folder, one fixed sed expression that must change exactly one line, then go test -run <the guarding tests> ./internal/gateway/; caught only when a test reports --- FAIL.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 558.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9bd77b5402ec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_154734Z_compose-test_9bd77b5`
