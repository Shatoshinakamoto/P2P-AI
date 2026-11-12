# 2026-11-12_082000Z_peer-node_f3c9086 — setup.ps1 PC check, both PowerShell editions and -Preset dev-all: multi-OS with host Ollama refused by Compose

- **Date (UTC) / duration:** 2026-11-12T08:20:00Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** f3c90869 / local/setup-ps1-pc-check
- **Area / components under test:** peer-node (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Plan steps 1-10 with PowerShell 5.1 and 7 after the Go node fix.

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread` on 2026-11-12T08:16:26Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

53 passed, 6 failed. Single node with host Ollama: approve, chat answered by llama3.2:1b on the host GPU, revoke, all pass in both editions.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Product fault: setup.ps1 -HostOllama with -Preset dev-all exits 5. The extra OS pairs (compose.os.<os>.yml) copy p2p-node through extends and wait for the bundled ollama, which compose.host-ollama.yml switches off: 'service p2p-node-ubuntu2604 depends on undefined service ollama'. Fixed in 03f85a60 (compose.host-ollama.os.<os>.yml, added by setup.ps1 and setup.sh).

## Verdict: fail

multi-OS start failed in both editions

## How to reproduce

Check out commit `f3c90869` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc4.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_082000Z_peer-node_f3c9086`
