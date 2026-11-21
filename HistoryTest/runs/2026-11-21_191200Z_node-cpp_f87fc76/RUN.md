# 2026-11-21_191200Z_node-cpp_f87fc76 — C++ node tests on Windows (MinGW) after the vectors() lifetime fix

- **Date (UTC) / duration:** 2026-11-21T19:12:00Z / not recorded
- **Requested by / task or thread:** Check roadmap status for all three projects
- **Commit / branch / PR:** f87fc764 / PR 610
- **Area / components under test:** node-cpp (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

The PC run of PR 610 crashed p2pnode_tests (SEGFAULT). Reproduced on the PC: activity_limit_vectors crashed with an access violation (exit -1073741819) because unit.cpp's vectors() returned a copy and the range-for iterated a subobject of the destroyed temporary. This run is the whole suite after the fix.

## How it was run

Separate worktree at 0457fcc on the PC with the unit.cpp fix (same change as f87fc76) plus a local-only [ RUN ] line on stderr in test_main.cpp (not committed); cmake -G Ninja (MinGW), cmake --build, p2pnode_tests.exe with stdout and stderr to files

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

146 passed, 0 failed (Windows skips the POSIX-only tests); before the fix the same binary crashed in activity_limit_vectors

passed 146, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `f87fc764` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/p2pnode_tests-windows.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_191200Z_node-cpp_f87fc76`
