# 2026-12-07_095037Z_nexus-native-live_cf1debd — E9b: Go node native lane against a real nexus-runtime, incl. embeddings (rerun)

- **Date (UTC) / duration:** 2026-12-07T09:50:37Z / 2.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** cf1debdcd2e0e66bfc09adba6e85100911e86dfb (plus uncommitted changes) / claude/project-thread-hkmdqq (E9b)
- **Area / components under test:** nexus-native-live (integration test)
- **Machine:** cloud container

## What was tested and why

TestNativeLiveRuntime with the E9b embed path: handshake, pass-list pin, generate + chat streams, and native embeddings via the runtime's /v1/embeddings (2 inputs), against nexus-runtime serve --profile p2p-ai (nexus-engine 8115f244) with qwen-t (qwen2.5-0.5b-instruct q8_0, digest f31ca027). Working tree on main cf1debdc. Env P2P_NEXUS_RUNTIME_LIVE_URL=loopback:11436 and _TOKEN_FILE exported to the test. Replaces invalid run 095030Z (skipped).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 2.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `cf1debdcd2e0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_095037Z_nexus-native-live_cf1debd`
