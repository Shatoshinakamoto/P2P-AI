# 2026-11-12_004442Z_node-cpp_a49cf8e — C++ node self-training: deliberate faults, first run (8 of 26 not caught)

- **Date (UTC) / duration:** 2026-11-12T00:44:42Z / 470.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** a49cf8e / not recorded
- **Area / components under test:** node-cpp (other test)
- **Machine:** cloud container

## What was tested and why

Whether the C++ node's self-training tests catch real faults: 26 faults put into the code one at a time; each must make a self_training test fail.

## How it was run

Run on the C++ port while it was still uncommitted work on top of main a49cf8e (the code of commit 4d6c3d8 before its test fixes). For each fault: edit one source file, cmake --build, p2pnode_tests self_training (31 tests then), restore.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

18 of 26 faults made a test fail; 8 did not: unknown battery allowed, window sign accepted, peripheral battery counted, enabled with no kind accepted, settling period skipped, user input ignored (all six in src/selftrain.cpp), a stop flag check on each chunk, and the check of a stop before the request is sent.

passed not counted, failed not counted, skipped not counted; duration 470.0 s.

## Failures and analysis

Test fault, not a product fault: tests/selftrain.cpp read the shared cases through a function that returned a copy, and a range-for over a subobject of that temporary (vectors()["config"]) iterated a destroyed object, so the shared-case loops checked nothing (C++17 extends the lifetime only of the expression's own result). Every src/selftrain.cpp fault slipped through for that reason. The two stream faults were covered twice over (cpp-httplib's stop() and the repeated stop), so no test isolated them.

## Verdict: fail

8 of 26 faults were not caught.

## How to reproduce

Check out commit `a49cf8e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/cpp_mutate_v1.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/cpp_mutate_run1.out`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_004442Z_node-cpp_a49cf8e`
