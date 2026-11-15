# 2026-11-15_045200Z_autopilot_bcb91d2 — autopilot

- **Date (UTC) / duration:** 2026-11-15T04:52:00Z / 1800.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve
- **Commit / branch / PR:** bcb91d2 / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Autopilot quick eval tier, round 2: the same tasks, model (qwen2.5-coder:7b on CPU), caps and stack as quick round 1, with one change: GATEWAY_AUTOPILOT_TERSE=true (short plan and work prompts). Purpose: measure the time and token saving of short output against quick round 1 (2026-11-15_035700Z_autopilot_d543eb2).

## How it was run

Windows PC batch run-autopilot-quick2.cmd on bundle apq2-bcb91d2 (sha256 c04d5ea297b8d6d93ca81c8a81b9d835e1333f74365815e57fe5b467f4a53eeb); ap-models.log confirms GATEWAY_AUTOPILOT_TERSE=true and P2P_NODE_MODELS=qwen2.5-coder:7b. Between d543eb2 and bcb91d2 only the terse switch and the mock Ollama (unused here) changed. Run by the production-ready thread's PC session.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `batch/run-autopilot-quick2.cmd` on 2026-11-15T05:41:38Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

1 of 3 passed (round 1: 2 of 3). calc PASS in 1 cycle, 125 s (round 1: 576 s). two_files FAIL, max_cycles, 370 s (round 1: FAIL, 500 s). inventory FAIL, max_cycles, 300 s (round 1: PASS, 345 s). Independent re-runs agree. Task time 795 s against 1,421 s (44% less); wall time about 30 min against 41. Log replay: generated tokens 1,532 against 2,699 (43% fewer), max per call 128 against 436, seconds in model calls 570 against 743 (23% less), but 46 model calls against 31.

passed 1, failed 2, skipped not counted; duration 1800.0 s.

## Failures and analysis

inventory: every short plan was the same vague task 'Identify issues' with no file or function named (round 1: 'Open report.py', 'Locate the report function in report.py'); the runs edited report.py without fixing test_sold_out_is_gone, the edits were rolled back and the mission stopped at 3 cycles. Plan titles in all three tasks lost their file names under the short plan prompt. two_files failed the same way as in round 1 (util.py changed, app.py test_high still fails).

## Verdict: partial

Partial: 2 of 3 tasks failed. The run is valid (same model, sha verified). One sample per task, so the lost inventory pass is weak evidence, but the vague plans point at the short plan prompt; the short work prompt carries the token saving.

## How to reproduce

On the PC: apq2-bcb91d2.bundle and run-autopilot-quick2.cmd in the batch folder, run the .cmd; logs in logs\q2-*.log. Comparison: python3 scripts/autopilot_log_replay.py --verbose <quick 1 run>/logs <this run>/logs

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/inventory-last-saved-file-of-failed-mission/report.py`: other evidence
- `artifacts/inventory-last-saved-file-of-failed-mission/store.py`: other evidence
- `artifacts/inventory-test-project-as-given/report.py`: other evidence
- `artifacts/inventory-test-project-as-given/store.py`: other evidence
- `artifacts/inventory-test-project-as-given/test_shop.py`: other evidence
- `artifacts/log-replay-q1-vs-q2.txt`: other evidence
- `artifacts/two_files-last-saved-file-of-failed-mission/util.py`: other evidence
- `artifacts/two_files-test-project-as-given/app.py`: other evidence
- `artifacts/two_files-test-project-as-given/test_app.py`: other evidence
- `artifacts/two_files-test-project-as-given/util.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/q2-bcb91d2/about.txt`: log of the run
- `logs/q2-bcb91d2/ap-clone.log`: log of the run
- `logs/q2-bcb91d2/ap-config.log`: log of the run
- `logs/q2-bcb91d2/ap-done.txt`: log of the run
- `logs/q2-bcb91d2/ap-env.log`: log of the run
- `logs/q2-bcb91d2/ap-models.log`: log of the run
- `logs/q2-bcb91d2/ap-ollama.log`: log of the run
- `logs/q2-bcb91d2/ap-pull.log`: log of the run
- `logs/q2-bcb91d2/ap-sha.txt`: log of the run
- `logs/q2-bcb91d2/ap-stack.log`: log of the run
- `logs/q2-bcb91d2/ap-up.log`: log of the run
- `logs/q2-bcb91d2/ap-warm.err`: log of the run
- `logs/q2-bcb91d2/ap-warm.log`: log of the run
- `logs/q2-bcb91d2/q2-calc.log`: log of the run
- `logs/q2-bcb91d2/q2-inventory.log`: log of the run
- `logs/q2-bcb91d2/q2-summary.txt`: log of the run
- `logs/q2-bcb91d2/q2-two_files.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/calc/calc.py`: test project as it was given to the test
- `projects/input/calc/test_calc.py`: test project as it was given to the test
- `projects/output/calc/calc.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_045200Z_autopilot_bcb91d2`
