# 2026-11-30_082425Z_winbox-codex_84f1947 — PC elevated escape probes of codex-elevated + p2psandbox codex-mode start-up checks

- **Date (UTC) / duration:** 2026-11-30T08:24:25Z / not recorded
- **Requested by / task or thread:** thread: Add Codex Windows sandbox support
- **Commit / branch / PR:** 84f19476 / PR 638
- **Area / components under test:** winbox-codex (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

After the one-time p2p-winbox-codex --setup (UAC accepted by Pheonix), check the codex-elevated isolation claims: other account, user profile unreadable, deny_read respected, writes limited, loopback and outbound network blocked, wall time enforced; and that p2psandbox in codex-elevated mode passes its start-up proof with a user-only work folder and refuses an Everyone-writable one.

## How it was run

wb2-probe.cmd --elevated runs wb_probe.py as the normal user against the thin-LTO release build (same build as run 2026-11-30_081947Z_winbox-codex_a903e98; the source is unchanged since). wb4-p2psandbox-check.ps1 runs p2psandbox.exe --check twice with test-only gateway settings.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Probes 19/19 pass. The sandbox ran as the offline sandbox account; a test secret in the user's profile was unreadable, with and without deny_read; writes were blocked in the user profile; curl to a loopback listener and to 1.1.1.1:443 failed with nothing received; a 30 s command was stopped at the 3 s wall limit. Info checks: Everyone-writable folders stay writable at both levels (documented limit). p2psandbox: (A) a work dir under LOCALAPPDATA passed and the info record shows isolation host-os, backend codex-elevated, backends [codex-elevated], exit 0; (B) a work dir under an Everyone:F folder was refused by the sibling-write probe, exit 2.

passed 21, failed 0, skipped not counted.

## Failures and analysis

A first elevated run gave 17/18 because the PC still had an older copy of wb_probe.py, without the user-profile write check. elevated_write_outside_blocked then failed on the Everyone:F folder, which is the documented limit, not a regression. After copying the current script, the result was 19/19. The 17/18 output was overwritten and is not kept.

## Verdict: pass

Every isolation claim of codex-elevated that the docs make held on the target OS, and the runner fails closed on an unsafe work root.

## How to reproduce

Windows: build (wb1-build.cmd), run p2p-winbox-codex.exe --setup once, then wb2-probe.cmd --elevated; build p2psandbox (wb3-p2psandbox.cmd) and run wb4-p2psandbox-check.ps1. Scripts are in projects/input.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/wb2--elevated.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wb2-probe.cmd`: test project as it was given to the test
- `projects/input/wb3-p2psandbox.cmd`: test project as it was given to the test
- `projects/input/wb4-p2psandbox-check.ps1`: test project as it was given to the test
- `projects/input/wb_probe.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- `results/wb2-out--elevated/results.json`: result file
- `results/wb2-out--elevated/summary.txt`: result file
- `results/wb4.log`: result file
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_082425Z_winbox-codex_84f1947`
