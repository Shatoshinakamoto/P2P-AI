# 2026-11-12_153723Z_compose-test_2e2d86c — compose-test safeguards: each removed safeguard is caught

- **Date (UTC) / duration:** 2026-11-12T15:37:23Z / 539.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2e2d86c1b7e7caf0bff8165a474ce294050b6e7e (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-test (unit test)
- **Machine:** cloud container

## What was tested and why

Mutation check of the new tests: nine safeguards of compose_up_test are removed one at a time in a throw-away copy of the commit (Auto-approve hold, broker network none, usable engine, node trust level, one test per node, the off-by-default gate, the exec policy in the runner, only the sanitized document sent, the node's message replaced), and the tests that guard each one must fail.

## How it was run

A scratch script (steps in NOTES.md): per mutant, git archive HEAD into a temp folder, one fixed sed expression that must change exactly one line, then go test -run <the guarding tests> ./internal/gateway/; a mutant counts as caught only when a test reports --- FAIL (not a build error).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 4, skipped 0 (packages); exit code 1; duration 539.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `2e2d86c1b7e7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_153723Z_compose-test_2e2d86c`
