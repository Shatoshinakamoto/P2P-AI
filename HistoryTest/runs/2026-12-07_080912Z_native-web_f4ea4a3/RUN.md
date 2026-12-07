# 2026-12-07_080912Z_native-web_f4ea4a3 — Native web tools e2e, --web unsandboxed (Linux, cloud)

- **Date (UTC) / duration:** 2026-12-07T08:09:12Z / 6.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** f4ea4a35be0bb3d59e446ee9ee0c8d2844d00e40 / not recorded
- **Area / components under test:** native-web (e2e test)
- **Machine:** cloud container

## What was tested and why

Built-in native sandbox e2e with the NB7 web runner in unsandboxed mode: gateway, Go node, p2psandbox in linux-native, p2pweb --native-host; web_fetch of a docs page through the egress proxy and a private address refused

## How it was run

scripts/native_sandbox_e2e.py --web unsandboxed as the non-root user nbtest (the native runner refuses root); p2p-nativebox from P2P-AI-Nodes/nativebox release build

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 6.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f4ea4a35be0b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_080912Z_native-web_f4ea4a3`
