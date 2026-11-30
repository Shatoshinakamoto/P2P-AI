# 2026-11-30_103605Z_winbox-codex_5c0a7ee — Codex Windows e2e: runner refused to start (loopback reachable); network check of the sandbox account

- **Date (UTC) / duration:** 2026-11-30T10:36:05Z / not recorded
- **Requested by / task or thread:** codex windows sandbox thread
- **Commit / branch / PR:** 5c0a7eec / 638
- **Area / components under test:** winbox-codex (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Live native end-to-end run (scripts/codex_windows_e2e.py) with the helper that now passes SystemRoot and other system variables to jobs, plus a direct network check (wb8_net.py) of what a codex-elevated job can reach, with the old and the new helper.

## How it was run

PC, Windows 11, normal user, Codex setup done earlier. e2e: gateway + mock Ollama + p2psandbox (codex-elevated, 127.0.0.1) + Go node with sandbox_addr. wb8_net.py: curl.exe -v inside codex-elevated to a 127.0.0.1 listener and to https://1.1.1.1/ (connect only), and whoami.exe.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

e2e: FAIL at step 1. p2psandbox refused to start: 'a codex-elevated job reached a loopback port; refusing (network not blocked)'. The start-up check worked as designed (fail closed). wb8 new helper: whoami = the CodexSandboxOffline account; outbound 1.1.1.1:443 blocked ('Bad access', exit 7); loopback listener REACHED (1 hit, exit 56). wb8 old helper (no SystemRoot): both fail with 'The requested service provider could not be loaded or initialized' (Winsock did not load), so earlier 'loopback blocked' results were not real.

passed 3, failed 2, skipped not counted.

## Failures and analysis

Codex's firewall rules (codex_sandbox_offline_block_loopback_tcp/udp, present and enabled) do not stop loopback connects of the sandbox account on this PC; Windows Firewall exempts loopback. Fix: P2P-AI's own WFP block for the account (netblock.rs), installed by --setup.

## Verdict: fail

No reason recorded.

## How to reproduce

python -I wb8_net.py <p2p-winbox-codex.exe> out.json ; D:\p2p-ai-ci\winbox\wb6-e2e.cmd (python -I scripts/codex_windows_e2e.py --helper <exe> --keep)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/e2e-gateway.log`: log of the run
- `logs/e2e-p2psandbox.log`: log of the run
- `logs/e2e.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wb8_net.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- `results/wb8-new.json`: result file
- `results/wb8-old.json`: result file
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_103605Z_winbox-codex_5c0a7ee`
