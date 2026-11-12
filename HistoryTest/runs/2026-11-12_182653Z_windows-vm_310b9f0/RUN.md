# 2026-11-12_182653Z_windows-vm_310b9f0 — Windows VM entry wrapper: final cases for part 2b

- **Date (UTC) / duration:** 2026-11-12T18:26:53Z / 62.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 310b9f0c42ece0ec0a1f837506f8de7992bad7db (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

The wrapper cases of run 2026-11-12_181648Z_windows-vm_310b9f0 after the wrapper started accepting the key file in /gateway as well as /keys (a remote gateway's key is in the operator's public folder, as for the node), with two new cases: a key path in a subfolder of /gateway is refused, and a remote gateway's key in /gateway (with an empty /keys) reaches dockur. Image rebuilt from the working tree before the run.

## How it was run

bash wrapper_cases.sh from the repository root against the rebuilt p2p-ai/windows-vm:dev (docker run with the wrapper as entry point and a stub in place of dockur's entry). No VM starts and nothing is downloaded.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 62.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `310b9f0c42ec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wrapper_cases.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182653Z_windows-vm_310b9f0`
