# 2026-11-12_084500Z_peer-node_03f85a6 — setup.ps1 PC check against a TLS gateway: 65 of 65 (PowerShell 5.1 and 7, single node and three OSes, host Ollama)

- **Date (UTC) / duration:** 2026-11-12T08:45:00Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 03f85a60 / local/setup-ps1-pc-check
- **Area / components under test:** peer-node (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

docs/testing/setup-ps1-pc-check-plan.md steps 1-10 on Windows 11 / Docker Desktop. Gateway host: deploy/gateway/compose.yml with TLS on both ports from a throwaway P-256 CA (SAN host.docker.internal), approval on, GATEWAY_EXEC=all. Node host: a fresh clone, setup.ps1 with -CaFile and -HostOllama. The node reaches the gateway only through its published port. Also two-host plan pass criteria 1-6 on one machine.

## How it was run

bash scripts/setup-ps1-pc-check.sh --editions 'powershell pwsh' --multi-os

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread` on 2026-11-12T08:16:26Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

65 passed, 0 failed. Node port TLS 1.3 with the test certificate, TLS 1.1 refused, plain http not served. Per edition: http URL, wrong key (named mismatch), wrong pin (named mismatch), token on the command line and 5 bad sandbox lists refused with no files written; single node starts, no published ports, token not in .env, secrets ACL one rule; attaches, chat 503 before approval, 200 with a real llama3.2:1b answer after, 503 after revoke; -Preset dev-all starts 7 services, every runner has only loopback, three nodes with distinct peer ids and the -debian12/-ubi9/-ubuntu2604 names.

passed 65, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `03f85a60` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc5.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_084500Z_peer-node_03f85a6`
