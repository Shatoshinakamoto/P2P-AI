# 2026-12-06_111628Z_desktop_010dcc5 — Hardware probe script on the Windows PC

- **Date (UTC) / duration:** 2026-12-06T11:16:28Z / 0.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 010dcc5f09515732a47e1c410b13d7808ac9f797 / PR 661
- **Area / components under test:** desktop (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

The exact PowerShell probe script from core/src/hardware.rs (drive D) run on Pheonix's Windows PC, to check its output matches parse_windows.

## How it was run

desktop-commander, cmd shell: powershell.exe -NoProfile -NonInteractive -Command <script>; output copied to results

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Script ran without errors. ram=96 GiB, virt=True True (hypervisor present), free ~678 GB on D:, two display adapters (AMD RX 580 8 GiB, AMD RX 7900 XT 20 GiB). parse_windows reads exactly these line shapes (unit test 'parsers' uses the same form): 96 GB memory, virtualization on, GPUs AMD 8 + AMD 20 -> all options available on this PC, split-model allowed (2 GPUs), gpu nvidia greyed out.

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Run the script in P2P-AI-Desktop/core/src/hardware.rs probe() with the drive letter of the setup folder

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_111628Z_desktop_010dcc5`
