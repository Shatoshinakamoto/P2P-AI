# 2026-11-15_200014Z_load_202df90 — Diagnostic: backend-crash chaos run, typescript nodes with temporary timing logs

- **Date (UTC) / duration:** 2026-11-15T20:00:14Z / 221.1 s
- **Requested by / task or thread:** TypeScript node stall after a backend crash (enterprise-release thread)
- **Commit / branch / PR:** 202df90a59a540db973c977b6c7b4589908c6e8a (plus uncommitted changes) / local/ts-crash-stall
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Diagnostic run, not evidence for a change: the TypeScript node carries TEMPORARY, uncommitted DIAG logs on stderr (every provider-Ollama request with its outcome and duration, and the phases of each heartbeat cycle; scratchpad ts_diag_patch.py), to find why its worst request after a backend crash is 7.3 s while the other nodes take 3.4 s.

## How it was run

bash scripts/load-soak.sh --lang typescript --chaos backend --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 221.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `202df90a59a5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/diag-typescript/chaos.log`: other evidence
- `artifacts/diag-typescript/load.log`: other evidence
- `artifacts/diag-typescript/metrics-end.txt`: other evidence
- `artifacts/diag-typescript/report.json`: other evidence
- `artifacts/diag-typescript/stack.log`: other evidence
- `artifacts/diag-typescript/stats.csv`: other evidence
- `artifacts/diag-typescript/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_200014Z_load_202df90`
