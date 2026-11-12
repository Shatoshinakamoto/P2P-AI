# 2026-11-12_010622Z_node-cpp_11ae2e5 — C++ node self-training: deliberate faults, second run (after the test fixes)

- **Date (UTC) / duration:** 2026-11-12T01:06:22Z / 716.3 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 11ae2e5ecf55eab7f96f44166c445b7afeee9810 / not recorded
- **Area / components under test:** node-cpp (other test)
- **Machine:** cloud container

## What was tested and why

Whether the C++ node's self-training tests catch real faults: 26 faults are put into the code one at a time (the gate removed, the not-idle and loaded checks removed, the abort made a no-op, the budget not charged, an unknown power source allowed, a signed time window accepted, a peripheral battery counted, the deadline never firing, the answer not capped, lines delivered after an abort, a stop before the request ignored, the settling period skipped, user input ignored, and others); after each the node is rebuilt and the self_training tests run; each fault must make at least one test fail.

## How it was run

cpp_mutate.py (in artifacts/) edits one source file in place, runs cmake --build and p2pnode_tests self_training (34 tests, GPU probe off), and restores the file. The first run (recorded separately) let 8 faults through; it showed that the shared-case tests iterated a destroyed copy of the cases and checked nothing. That was fixed (vectors() returns a reference; a guard test checks every section is there), two stream tests were added, and the abort check moved to every line.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 716.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 cpp_mutate.py P2P-AI-Nodes/CPP <configured build dir>

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/cpp_mutate.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_010622Z_node-cpp_11ae2e5`
