# 2026-11-30_231532Z_p2-click-through_b023622 — Desktop app click-through: Windows jobs on this computer (Codex sandbox), job end to end

- **Date (UTC) / duration:** 2026-11-30T23:15:32Z / not recorded
- **Requested by / task or thread:** ADR-037 P2 click-through
- **Commit / branch / PR:** b023622a / 642
- **Area / components under test:** p2-click-through (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The P2 desktop app pieces on Windows 11 Pro (build 26300) with Docker Desktop 29.9.2: the container engine picker, the 'Windows jobs run in' picker and the 'Windows jobs on this computer' panel, then one real Windows job through gateway -> <name>-winhost node -> bridge -> p2psandbox.exe (codex-elevated) to check it runs as Codex's sandbox account.

## How it was run

Built on the PC: p2p-winbox-codex, Codex's two programs and p2psandbox into winbox-bin; desktop app (npm run release) at b023622a. In the app: role Both, Container engine Docker, Windows jobs 'This computer, Codex sandbox' (the Windows VM options turned off), Developer tools on; each 'opens' confirmation shown and accepted; Set up (built images and started the stack). Copied the programs to the setup folder's winbox-bin. Panel: Check again, Start runner. Then python -I job.py <setup folder> <results.json> (harness in artifacts).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Panel: Programs Found, Codex sandbox setup Done (Codex rust-v0.172.0), Runner Running on 127.0.0.1:7400; it stayed Done after Start runner. The node's isolation probe and two tool jobs ran on the runner. job.py 7/7 pass: winhost node attached, Windows copy placed on codex-elevated, run_command read a.txt in the copy, whoami shows a CodexSandbox account and not the signed-in user.

passed 7, failed 0, skipped not counted.

## Failures and analysis

Two product bugs found at fe261411 and fixed in b023622a: (1) Start runner failed with role Both because the gateway's public key was only in the gateway volume (setup.sh now copies it at start; the app copies it at Start runner); (2) after Start runner the panel went back to 'Needed' and Start runner turned off (refresh dropped the last Codex check). First job.py try had 3 harness faults (node name match, key without the admin role GATEWAY_EXEC=admin needs) -- see artifacts/first-try.txt; the second try is the result.

## Verdict: pass

No reason recorded.

## How to reproduce

Build the programs (docs/features/codex-windows-sandbox.md section 4) and the app; in the app pick the choices above, Set up, put the programs in <setup folder>\winbox-bin, Start runner, run python -I job.py %APPDATA%\P2P-AI\deploy\volunteer results.json

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/first-try.txt`: other evidence
- `artifacts/job.py`: other evidence
- `artifacts/setup-env-and-containers.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/runner.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/job-results.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_231532Z_p2-click-through_b023622`
