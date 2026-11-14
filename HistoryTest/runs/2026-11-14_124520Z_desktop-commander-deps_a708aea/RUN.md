# 2026-11-14_124520Z_desktop-commander-deps_a708aea — Desktop Commander pinned npm tree: audit and age

- **Date (UTC) / duration:** 2026-11-14T12:45:20Z / 47.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** a708aea6d0e8a94a7ffdd403dc3f228b3cfa06e3 / claude/project-thread-zbymsc
- **Area / components under test:** desktop-commander-deps (scan test)
- **Machine:** cloud container

## What was tested and why

Supply-chain check of deploy/desktop-commander/package-lock.json (Desktop Commander 0.3.1 and its tree): npm audit, packages with install scripts, entries without an integrity hash, packages published in the last two weeks

## How it was run

bash projects/input/scan.sh projects/input/ages.py (npm audit --package-lock-only, its exit code kept out of the script's; npm view for every package's publish date), live registry and advisory data of 2026-11-14

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 47.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a708aea6d0e8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/ages.py`: test project as it was given to the test
- `projects/input/scan.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_124520Z_desktop-commander-deps_a708aea`
