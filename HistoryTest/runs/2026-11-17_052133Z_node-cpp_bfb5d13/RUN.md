# 2026-11-17_052133Z_node-cpp_bfb5d13 — C++ node suite with client_access parsing

- **Date (UTC) / duration:** 2026-11-17T05:21:33Z / 44.3 s
- **Requested by / task or thread:** client-discovery-C1
- **Commit / branch / PR:** bfb5d13f135d61628707b337b5386f7e4420b6ac (plus uncommitted changes) / claude/project-thread-c44h2m
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

Whole C++ node test binary including discovery_client_access_vectors.

## How it was run

Built in a scratch folder with CMake. github.com archive downloads are blocked in the cloud container, so nlohmann/json v3.11.3 came as the single header from raw.githubusercontent.com (sha256 9bea4c8066ef4a1c206b2be5a36302f8926f7fdc6087af5d20b417d0cf103ea6) and zlib from the system, through FETCHCONTENT_SOURCE_DIR_*; cpp-httplib and Monocypher came from their pinned URLs and hashes. P2P_NODE_GPU_PROBE=0.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 44.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bfb5d13f135d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_052133Z_node-cpp_bfb5d13`
