# 2026-12-06_130107Z_native-sandbox_edf8354 — Built-in native sandbox e2e on the Windows PC (windows-mxc): 10/10

- **Date (UTC) / duration:** 2026-12-06T13:01:07Z / 46.0 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** edf83549 / claude/project-thread-tzb64y
- **Area / components under test:** native-sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/native_sandbox_e2e.py on Windows 11: gateway + Go node + p2psandbox windows-mxc; Windows copy with flow windows.backends [windows-mxc]; tools confined.

## How it was run

D:\p2p-ai-ci\nb3\nb-e2e.cmd (fetch branch, MSVC build, e2e). Response excerpts trimmed from the log.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

10 passed, 0 failed: runner proof, attach, sync placed on windows-mxc and ready, run_command reads a.txt, outside read and write denied, no loopback connection, copies list names windows-mxc.

passed 10, failed 0, skipped not counted; duration 46.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

On Windows 11: build p2p-nativebox with the MSVC toolchain, then python scripts/native_sandbox_e2e.py --helper <abs path>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/nb-e2e-run3.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_130107Z_native-sandbox_edf8354`
