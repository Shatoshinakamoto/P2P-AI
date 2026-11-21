# 2026-11-17_131853Z_load_119d06e — 24 h soak on the Windows PC (mock backends): aborted after 14 h 43 min by a Windows Update restart

- **Date (UTC) / duration:** 2026-11-17T13:18:53Z / 52981.0 s
- **Requested by / task or thread:** admin checks, soak and real-model tests thread
- **Commit / branch / PR:** 119d06e / #586
- **Area / components under test:** load (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

First 24 h soak of the load stack (gateway, two Go nodes, two mock Ollama backends) to look for slow leaks and drift that the 1 h soak cannot show.

## How it was run

Docker Desktop on the PC, compose.yml + compose.multi.yml + compose.load.yml, 4 clients, 1.5 req/s, mixed streaming, model mock-model:1b. docker stats sampled every 300 s into stats.csv. The load report (report.json) is written only when load_test.py ends.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

docker stats ran from 13:19Z to 04:01:54Z on 2026-11-18 (176 samples per container), then stopped. Memory over 14.7 h: gateway 15 -> 35 MiB (of 512), node-a 28 -> 28 MiB, node-b 25 -> 25 MiB, mock-ollama 41 -> 95 MiB (of 128), mock-ollama-b 23 -> 77 MiB (of 128). Nodes flat; gateway grew slowly (about 1.4 MiB/h, levelling off after hour 11); both mock backends grew steadily (about 3.7 and 3.7 MiB/h). No report.json, so no request counts, error rate or latency.

passed not counted, failed not counted, skipped not counted; duration 52981.0 s.

## Failures and analysis

The PC restarted between 04:02Z and 04:10Z on 2026-11-18 (Windows Update events at 04:17Z right after the boot, boot again at 05:58Z). The restart killed Docker and load_test.py before they wrote the report, so the run has no pass/fail result. This is an environment abort, not a product failure. Secondary observation: the mock Ollama containers would reach their 128 MiB limit after roughly 9 more hours at this rate; the mock is test-only, but a rerun should watch it.

## Verdict: invalid

aborted by an operating-system restart at 14 h 43 min; no load report was written

## How to reproduce

On a PC with Windows Update restarts paused for 24 h (Settings > Windows Update > Pause), run the command above from a checkout of 119d06e or later.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/windows-boot-events.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/load.log`: log of the run
- `logs/run.txt`: log of the run
- `logs/up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/stats.csv`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131853Z_load_119d06e`
