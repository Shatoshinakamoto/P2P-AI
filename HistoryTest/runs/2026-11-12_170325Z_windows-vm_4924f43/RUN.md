# 2026-11-12_170325Z_windows-vm_4924f43 — Windows VM entry wrapper: refusals, deny-by-default environment, prepared marker

- **Date (UTC) / duration:** 2026-11-12T17:03:25Z / 13.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4924f43c79183bf3e1c8723a1843b495267f4ac1 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

The entry wrapper after the VNC finding: every refused setting stops with its exit code and fixed message and never prints the password; the good case reaches dockur; the prepared marker only after a clean exit. New: a stub in place of dockur's entry prints the variables it receives; in run and prepare mode only the allow-listed names arrive (forced DISPLAY=disabled, PROTECT=Y, NETWORK=passt), although the container was given MONITOR, QMP, SERIAL, DISPLAY, VGA, GPU, LANGUAGE and an unrelated variable; a foreign http_proxy in prepare mode is refused.

## How it was run

Scratch harness wrapper_cases.sh (copied into projects/input); image p2p-ai/windows-vm:dev sha256:2f50918fcf9f rebuilt from this commit (wrapper SHA-256 b21b5431 in the image and the file); docker run --network none --cap-drop ALL, TEST ONLY stub bind mounts over /run/entry.sh.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 11, skipped 0 (packages); exit code 1; duration 13.0 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `4924f43c7918` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wrapper_cases.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_170325Z_windows-vm_4924f43`
