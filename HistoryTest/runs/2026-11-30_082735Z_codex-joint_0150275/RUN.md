# 2026-11-30_082735Z_codex-joint_0150275 — p2psandbox.exe --check in codex-elevated mode on the PC (record for the joint check)

- **Date (UTC) / duration:** 2026-11-30T08:27:35Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 01502757 / PR 637 with PR 638
- **Area / components under test:** codex-joint (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

The sandbox record the Codex thread's p2psandbox.exe (PR 638 build) prints in codex-elevated mode, which the gateway must parse.

## How it was run

PowerShell: P2P_SANDBOX_BACKEND=codex-elevated, P2P_SANDBOX_CODEX_HELPER=<the helper build>, P2P_SANDBOX_WORK_DIR=a user-only folder under LOCALAPPDATA, P2P_SANDBOX_GATEWAY_ID=joint-test-gw and a throw-away random public key file; then p2psandbox.exe --check.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

exit 0; isolation host-os, backend codex-elevated, backends [codex-elevated], network none, platform windows/amd64. The default (vm) mode refused on the desktop with exit 2 because the desktop firewall does not block outbound, which is expected (vm is the record of the runner inside the VM).

passed 1, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Joint interface check between PR 637 (gateway) and PR 638 (node side).

## How to reproduce

Check out commit `01502757` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/check-out.json`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_082735Z_codex-joint_0150275`
