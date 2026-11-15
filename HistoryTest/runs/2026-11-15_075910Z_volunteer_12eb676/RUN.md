# 2026-11-15_075910Z_volunteer_12eb676 — Restructure PR checks after rebasing on main d2491a32

- **Date (UTC) / duration:** 2026-11-15T07:59:10Z / 13.7 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 12eb6765be5e3fcb6b12400854227557a83de4ce / PR #493
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

After rebasing PR 493 on main with the CPU speed-ups (PR 487), keeping both sides in every conflict: the volunteer setup tests, options list, setup.ps1 test (skips off Windows), and main's ollama-guard, replay and cpu_bench tests, plus docs bundle and links.

## How it was run

bash postrebase.sh (artifact). Conflicts were only in docs/CHANGELOG.md, docs/SECURITY-LOG.md, docs/README.md (both sides kept) and generated files (regenerated). Every ## heading of both sides' changelog and security log and every docs index row of both sides was checked to be present.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 50, failed 0, skipped 5 (tests); exit code 0; duration 13.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash postrebase.sh from the artifacts folder in a checkout of this commit

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/postrebase.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_075910Z_volunteer_12eb676`
