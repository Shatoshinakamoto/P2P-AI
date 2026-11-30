# 2026-11-30_081947Z_winbox-codex_a903e98 — PC rebuild of p2p-winbox-codex (thin LTO, strip) + probes without setup + p2psandbox codex refusal

- **Date (UTC) / duration:** 2026-11-30T08:19:47Z / not recorded
- **Requested by / task or thread:** thread: Add Codex Windows sandbox support
- **Commit / branch / PR:** a903e98e / claude/project-thread-wzspdq
- **Area / components under test:** winbox-codex (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

The smaller release build behaves the same as before (contract tests, non-elevated probes), and p2psandbox in codex-elevated mode refuses to start before setup, and refuses codex-restricted.

## How it was run

wb1-build.cmd on the PC (cargo test --locked --release, then cargo build --locked --release --bins), wb2-probe.cmd as the normal user, then p2psandbox.exe --check (built from the same commit with go build ./cmd/p2psandbox) with test-only gateway settings (dummy public key) and P2P_SANDBOX_WORK_DIR under %LOCALAPPDATA%.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

cargo test 13/13; probes 11/11; p2psandbox --check refused both cases with exit 2 as expected (2 checks). Exe sizes 9-19 MB, down from about 79 MB.

passed 26, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

All checks pass; the elevated probes still need the one-time setup.

## How to reproduce

As run 2026-11-30_075506Z_winbox-codex_5fe7f96; p2psandbox settings in results/p2psandbox-check.txt.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/build.log`: log of the run
- `logs/wb2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/p2psandbox-check.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- `results/wb2-out/results.json`: result file
- `results/wb2-out/summary.txt`: result file

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_081947Z_winbox-codex_a903e98`
