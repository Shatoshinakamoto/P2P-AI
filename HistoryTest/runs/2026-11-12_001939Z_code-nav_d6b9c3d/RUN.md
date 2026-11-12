# 2026-11-12_001939Z_code-nav_d6b9c3d — find_definition tests by name (code-nav 0.1.0)

- **Date (UTC) / duration:** 2026-11-12T00:19:39Z / 1.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** d6b9c3d4d998b4de0cc3f44fba747c16e5fac1a0 / claude/project-thread-zbymsc
- **Area / components under test:** code-nav (unit test)
- **Machine:** cloud container

## What was tested and why

The new find_definition tool through the tool route against a fake node answering search_text: definitions in Python, Go, JavaScript, Ruby and shell files, test files last, qualified names, the second search without letter case, names only used, bad arguments refused before any node call, a folder outside the workspace, hostile node hits dropped and control characters removed, a failed search, read class of the gateway kind; plus the tests whose expectations changed (agent examples, MCP tool lists, toolkit registry).

## How it was run

go test -v -count=1 -run with the test names, Go 1.27.4 (the gateway image's version)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 0 (tests); exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d6b9c3d4d998` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_001939Z_code-nav_d6b9c3d`
