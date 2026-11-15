# 2026-11-15_075503Z_load_55cbe5b — Load test with two typescript nodes after instant pickup, 4 clients at 3 req/s, 60 s

- **Date (UTC) / duration:** 2026-11-15T07:55:03Z / 87.0 s
- **Requested by / task or thread:** Node routing: instant pickup and measured start latency (enterprise-release thread)
- **Commit / branch / PR:** 55cbe5b2189dfa6744a8aa47b2e53cc0618dc517 / local/instant-pickup
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Job pickup with instant pickup in the typescript node against the Go gateway (deploy/compose.yml + compose.multi.yml + compose.load.yml, test-only mock Ollama). Before it, the Python node's good answers took about 1 s (p50 1,021 ms, run 2026-11-12_065233Z_load_ef510fd), the Go node's about 10 ms (2026-11-14_185951Z_load_22386c2).

## How it was run

bash scripts/load-soak.sh --lang typescript --duration 60 --concurrency 4 --rate 3 --keys 2 --window 15 -- --allow-status 429,503

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 87.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `55cbe5b2189d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/typescript/load.log`: other evidence
- `artifacts/typescript/metrics-end.txt`: other evidence
- `artifacts/typescript/report.json`: other evidence
- `artifacts/typescript/stack.log`: other evidence
- `artifacts/typescript/stats.csv`: other evidence
- `artifacts/typescript/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_075503Z_load_55cbe5b`
