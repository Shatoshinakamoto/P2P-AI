# 2026-11-12_005616Z_offline-docs_4b8493f — lookup_docs tests by name (offline-docs 0.1.0)

- **Date (UTC) / duration:** 2026-11-12T00:56:16Z / 8.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4b8493f6f2185e188797511b2af116514eaa5d09 / claude/project-thread-zbymsc
- **Area / components under test:** offline-docs (unit test)
- **Machine:** cloud container

## What was tested and why

The new lookup_docs tool: the step it builds and every refused argument (flags, paths out, shell or code syntax, unknown languages, bad offsets), the programs' size and syntax, the parser of the LOOKUP line with hostile output, the programs run with the real python3 and go (standard library, builtins, paging, a project json.py and package that must never be imported, a project Go package, missing names), and the tool route against a fake sandbox runner (editor role, no approval, refused arguments never reach the runner); plus the agent example and registry tests.

## How it was run

go test -v -count=1 -run with the test names, Go 1.27.4, python3 3.13 of the cloud machine

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (tests); exit code 0; duration 8.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4b8493f6f218` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_005616Z_offline-docs_4b8493f`
