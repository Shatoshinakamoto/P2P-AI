# 2026-11-15_035700Z_autopilot_d543eb2 — autopilot

- **Date (UTC) / duration:** 2026-11-15T03:57:00Z / 2460.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve
- **Commit / branch / PR:** d543eb2 / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Autopilot quick eval tier, round 1 (baseline for the CPU speed-up work): calc, two_files and inventory once each with SMOKE_MAX_CYCLES=3 and SMOKE_AP_TIMEOUT_S=1200, the same qwen2.5-coder:7b model on CPU as rounds 4 to 8, experience hints off, short-output prompts off.

## How it was run

Windows PC batch run-autopilot-quick1.cmd on bundle apq1-d543eb2 (sha256 b954f7459bc37f23bf1c54634ca23e8c061e585cde1afc0a39f3abfa1f771717): real Ollama in Docker (compose.ollama.yml), real Go node and sandbox, deploy/smoke_autopilot.py per task, images built once. Run by the production-ready thread's PC session.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `batch/run-autopilot-quick1.cmd` on 2026-11-15T04:53:48Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

2 of 3 tasks passed: calc PASS (2 cycles, 576 s), inventory PASS (2 cycles, 345 s), two_files FAIL (max_cycles at 3, 500 s). The independent re-runs agree with the Autopilot verdicts. Wall time about 41 minutes, of which the three tasks took 1,421 s (24 min) and stack setup the rest. Log replay: 31 model calls, 2,699 generated tokens (max 436 per call), 743 s inside model calls (52% of task time); 25.4% of generated tokens were replies the finish guard sent back, 13.4% final replies.

passed 2, failed 1, skipped not counted; duration 2460.0 s.

## Failures and analysis

two_files: the model fixed util.py but app.py still fails test_high after 3 cycles; the mission stopped at its cycle cap (max_cycles). Expected on this task (2 of 6 earlier attempts passed). The smoke checks that need a completion dossier fail with it, as they do for every unfinished mission.

## Verdict: partial

Partial: two_files did not pass; the run itself is valid (same model, sha verified, verdicts confirmed by independent re-runs).

## How to reproduce

On the PC: put apq1-d543eb2.bundle and run-autopilot-quick1.cmd in the batch folder and run the .cmd; logs land in logs\q1-*.log. Analysis: python3 scripts/autopilot_log_replay.py --verbose <this run>/logs

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/log-replay.txt`: other evidence
- `artifacts/two_files-last-saved-file-of-failed-mission/util.py`: other evidence
- `artifacts/two_files-test-project-as-given/app.py`: other evidence
- `artifacts/two_files-test-project-as-given/test_app.py`: other evidence
- `artifacts/two_files-test-project-as-given/util.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/q1-d543eb2/about.txt`: log of the run
- `logs/q1-d543eb2/ap-clone.log`: log of the run
- `logs/q1-d543eb2/ap-config.log`: log of the run
- `logs/q1-d543eb2/ap-done.txt`: log of the run
- `logs/q1-d543eb2/ap-env.log`: log of the run
- `logs/q1-d543eb2/ap-models.log`: log of the run
- `logs/q1-d543eb2/ap-ollama.log`: log of the run
- `logs/q1-d543eb2/ap-pull.log`: log of the run
- `logs/q1-d543eb2/ap-sha.txt`: log of the run
- `logs/q1-d543eb2/ap-stack.log`: log of the run
- `logs/q1-d543eb2/ap-up.log`: log of the run
- `logs/q1-d543eb2/ap-warm.err`: log of the run
- `logs/q1-d543eb2/ap-warm.log`: log of the run
- `logs/q1-d543eb2/q1-calc.log`: log of the run
- `logs/q1-d543eb2/q1-inventory.log`: log of the run
- `logs/q1-d543eb2/q1-summary.txt`: log of the run
- `logs/q1-d543eb2/q1-two_files.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/calc/calc.py`: test project as it was given to the test
- `projects/input/calc/test_calc.py`: test project as it was given to the test
- `projects/input/inventory/report.py`: test project as it was given to the test
- `projects/input/inventory/store.py`: test project as it was given to the test
- `projects/input/inventory/test_shop.py`: test project as it was given to the test
- `projects/output/calc/calc.py`: finished project after the run
- `projects/output/inventory/report.py`: finished project after the run
- `projects/output/inventory/store.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_035700Z_autopilot_d543eb2`
