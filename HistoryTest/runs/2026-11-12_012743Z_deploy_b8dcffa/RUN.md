# 2026-11-12_012743Z_deploy_b8dcffa — Node entrypoint: self-training switch tests

- **Date (UTC) / duration:** 2026-11-12T01:27:43Z / 2.6 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** b8dcffaaae343869a57606316f8e4633a18324c4 / not recorded
- **Area / components under test:** deploy (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/node-native-entrypoint.sh writes the self_training block from P2P_NODE_SELF_TRAINING and five caps. The tests run the real script (container paths mapped to a temp folder, a stand-in node command) and check: off by default, empty Compose values, the eval-only block, every setting, the limits, 42 bad values that must exit 2 before any config is written, caps without the switch, valid JSON next to other optional lines; every written block is also checked by the Python node's own validator.

## How it was run

python3 -I scripts/test_node_entrypoint.py under dash 0.5 (the only POSIX shell here besides bash; busybox is not installed in the cloud image).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 0; exit code 0; duration 2.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_node_entrypoint.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_012743Z_deploy_b8dcffa`
