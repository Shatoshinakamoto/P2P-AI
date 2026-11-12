# 2026-11-12_170359Z_windows-vm_87282cc — Windows VM entry wrapper: refusals, deny-by-default environment, prepared marker (re-run)

- **Date (UTC) / duration:** 2026-11-12T17:03:59Z / 37.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 87282ccab2ea42749cbad2cf0fe677e645b56051 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

Re-run of 2026-11-12_170325Z on the fixed commit (an unset USER_PORTS is empty). Every refused setting stops with its exit code and fixed message and never prints the password; the good case reaches dockur; the prepared marker only after a clean exit; a stub in place of dockur's entry shows that in run and prepare mode only the allow-listed names arrive (forced DISPLAY=disabled, PROTECT=Y, NETWORK=passt), although the container was given MONITOR, QMP, SERIAL, DISPLAY, VGA, GPU, LANGUAGE and an unrelated variable; a foreign http_proxy in prepare mode is refused.

## How it was run

Scratch harness wrapper_cases.sh (copied into projects/input); image p2p-ai/windows-vm:dev sha256:18ab1f3d9444 rebuilt from this commit (same wrapper SHA-256 in the image and the file); docker run --network none --cap-drop ALL, TEST ONLY stub bind mounts over /run/entry.sh.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 37.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `87282ccab2ea` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wrapper_cases.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_170359Z_windows-vm_87282cc`
