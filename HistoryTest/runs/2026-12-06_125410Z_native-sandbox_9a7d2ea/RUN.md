# 2026-12-06_125410Z_native-sandbox_9a7d2ea — Built-in native sandbox e2e on the Windows PC (windows-mxc), first run

- **Date (UTC) / duration:** 2026-12-06T12:54:10Z / 145.0 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** 9a7d2eaa / claude/project-thread-tzb64y
- **Area / components under test:** native-sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/native_sandbox_e2e.py on Windows 11: gateway + Go node + p2psandbox windows-mxc, Windows copy with flow windows.backends [windows-mxc].

## How it was run

D:\p2p-ai-ci\nb3\nb-e2e.cmd: fetch branch, MSVC build of p2p-nativebox, python scripts\native_sandbox_e2e.py --helper <abs exe>.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

3 passed, 7 failed. The runner passed its MXC start-up proof and attached; the sync was refused 422 policy_narrow_only because the gateway's default GATEWAY_FLOW_WINDOWS_BACKENDS ceiling did not include windows-mxc (the admin form said it did).

passed 3, failed 7, skipped not counted; duration 145.0 s.

## Failures and analysis

Real finding, fixed in f193298a (windows-mxc added to the default ceiling). Every later failure follows from the refused sync.

## Verdict: fail

No reason recorded.

## How to reproduce

On Windows 11: cargo +stable-x86_64-pc-windows-msvc build --release --locked in P2P-AI-Nodes/nativebox, then python scripts/native_sandbox_e2e.py --helper <abs path>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/nb-e2e-run1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_125410Z_native-sandbox_9a7d2ea`
