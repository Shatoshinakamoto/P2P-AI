# 2026-11-14_184812Z_autopilot_13f8b01 — Autopilot eval round 7 on the PC: six tasks, CPU-only 7B model

- **Date (UTC) / duration:** 2026-11-14T18:48:12Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 13f8b01 / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Measure Autopilot task pass rate with repeats (calc, two_files, config_merge, csv_line, inventory, slugify)

## How it was run

Docker stack on the PC from bundle apev7-13f8b01 (sha256 d598ea56...), run 1-2 per task, independent re-run of each task's tests after the run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/autopilot/ev7-13f8b01` on 2026-11-14T18:48:13Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

calc 1/1, two_files 2/2, config_merge 0/2, csv_line 0/2, inventory 0/2, slugify 0/2: 3 of 11 runs passed. Failed runs stopped on max_cycles or max_minutes; no completion dossier was produced for them. Event-log hash chains verified in the failed runs.

passed 3, failed 8, skipped not counted.

## Failures and analysis

8 runs ended without passing tests (wrong logic, e.g. test_result_is_separate, test_sorted, test_escaped_quote). Small-model limit, not infrastructure.

## Verdict: partial

Partial: pass rate is a measurement, not a defect; the stack ran to completion.

## How to reproduce

Load bundle apev7-13f8b01 on the PC and run run-autopilot-evals7.cmd (about 6-8 h, CPU only)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ev7-13f8b01/about.txt`: log of the run
- `logs/ev7-13f8b01/ap-clone.log`: log of the run
- `logs/ev7-13f8b01/ap-config.log`: log of the run
- `logs/ev7-13f8b01/ap-done.txt`: log of the run
- `logs/ev7-13f8b01/ap-env.log`: log of the run
- `logs/ev7-13f8b01/ap-models.log`: log of the run
- `logs/ev7-13f8b01/ap-ollama.log`: log of the run
- `logs/ev7-13f8b01/ap-pull.log`: log of the run
- `logs/ev7-13f8b01/ap-sha.txt`: log of the run
- `logs/ev7-13f8b01/ap-stack.log`: log of the run
- `logs/ev7-13f8b01/ap-up.log`: log of the run
- `logs/ev7-13f8b01/ap-warm.err`: log of the run
- `logs/ev7-13f8b01/ap-warm.log`: log of the run
- `logs/ev7-13f8b01/ev7-calc-r1.log`: log of the run
- `logs/ev7-13f8b01/ev7-config_merge-r1.log`: log of the run
- `logs/ev7-13f8b01/ev7-config_merge-r2.log`: log of the run
- `logs/ev7-13f8b01/ev7-csv_line-r1.log`: log of the run
- `logs/ev7-13f8b01/ev7-csv_line-r2.log`: log of the run
- `logs/ev7-13f8b01/ev7-inventory-r1.log`: log of the run
- `logs/ev7-13f8b01/ev7-inventory-r2.log`: log of the run
- `logs/ev7-13f8b01/ev7-slugify-r1.log`: log of the run
- `logs/ev7-13f8b01/ev7-slugify-r2.log`: log of the run
- `logs/ev7-13f8b01/ev7-summary.txt`: log of the run
- `logs/ev7-13f8b01/ev7-two_files-r1.log`: log of the run
- `logs/ev7-13f8b01/ev7-two_files-r2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_184812Z_autopilot_13f8b01`
