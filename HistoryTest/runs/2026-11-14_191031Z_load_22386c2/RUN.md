# 2026-11-14_191031Z_load_22386c2 — Chaos: gateway restarted at 90 s during load, Go nodes (no recovery)

- **Date (UTC) / duration:** 2026-11-14T19:10:31Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 22386c23 / local/chaos-runs
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Not described.

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread (load-soak.sh --out)` on 2026-11-14T19:17:06Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

1,908 requests: 136 answered 200, all before the restart; after it 21 answered 401, 4 lost their connection, and 1,747 got 429. load_test.py reported pass (1.3 % errors, under the 5 % budget, with 429 counted as shedding), which is wrong: nothing was served after the restart.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Test-setup fault plus a gap in the tool. deploy/compose.yml keeps API keys in memory (no GATEWAY_STATE_FILE), so the restart erased the throwaway keys; the clients' 401s then tripped the auth-failure lockout (429). The production gateway file keeps keys in GATEWAY_STATE_FILE. Fixed afterwards: compose.load.yml sets GATEWAY_STATE_FILE, and load_test.py --require-recovery fails a run whose last full window has no successes or has errors.

## Verdict: fail

see results

## How to reproduce

Check out commit `22386c23` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/load.log`: log of the run
- `logs/stack.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/chaos.log`: result file
- `results/metrics-end.txt`: result file
- `results/report.json`: result file
- `results/stats.csv`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_191031Z_load_22386c2`
