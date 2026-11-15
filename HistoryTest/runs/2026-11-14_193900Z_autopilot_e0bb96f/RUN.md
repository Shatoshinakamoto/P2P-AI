# 2026-11-14_193900Z_autopilot_e0bb96f — Autopilot eval round 8 on the PC: experience-hints A/B, B arm (hints on), qwen2.5-coder:7b (e0bb96f)

- **Date (UTC) / duration:** 2026-11-14T19:39:00Z / 25380.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** e0bb96f / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

B arm of the experience-hints A/B (ADR-023 S1b, #470): the same task runs as round 7 (A arm, hints off, HistoryTest/runs/2026-11-14_184812Z_autopilot_13f8b01) with GATEWAY_EXPERIENCE=true and GATEWAY_EXPERIENCE_HINTS=true, so each Autopilot work run gets one fixed line naming this gateway's best-supported tool order. A seed phase first fills the experience store.

## How it was run

Batch script run-autopilot-evals8.cmd on the PC (copy in artifacts/): one stack from the bundle (sha256 67262ab5...), bundled CPU Ollama, Auto-approve on (throw-away stack), Auto Improve skipped, per task wait 3600 s (max_minutes 55). Seed phase r0: calc, off_by_one, two_bugs, lru_cache, intervals once. Measured phase: two_files, slugify, inventory, csv_line, config_merge twice each (r1, r2). The store stays in the running gateway across tasks. Logs under logs/ev8-e0bb96f/. projects/ hold the five passed runs (named task-rN); artifacts/ hold the failed runs' given project and last saved files.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs on the test PC, handed over in /mnt/project-files/history-in/autopilot/ev8-e0bb96f` on 2026-11-15T02:47:16Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Seed phase 4 of 5 (calc 155 s, off_by_one 850 s, lru_cache 450 s, intervals 1606 s; two_bugs stopped at max_minutes after 11 cycles, but the smoke script's independent re-run of the final files passed, so the last run fixed it after the last verification). Measured phase 1 of 10: slugify r2 passed (850 s), the first slugify pass in rounds 4 to 8; two_files 0 of 2, slugify 1 of 2, inventory 0 of 2, csv_line 0 of 2, config_merge 0 of 2. Round 7 (A arm, hints off, 13f8b01) measured phase: 2 of 10 (two_files 2 of 2, the rest 0). Smoke checks 251 of 300. Every work run got a hint: experience_hint=2 per run in the INFO lines, which is one run.experience_hint event printed twice in the log (event stream and saved events file).

passed 251, failed 49, skipped 0; duration 25380.0 s.

## Failures and analysis

No product or harness fault in the stack. Weak-task failures are the model's logic, as in rounds 4 to 7 (two_files clamp returns 0, inventory still lists sold-out items, csv_line drops doubled quotes, config_merge shares nested dicts). Finding for the gateway: two_bugs ended max_minutes with the fix already written; the wall-clock stop came before a final verification. Confounds: the A arm ran on 13f8b01, the B arm on e0bb96f (later main); one or two samples per task.

## Verdict: partial

Hints were delivered on every work run but showed no gain: 1 of 10 measured runs passed with hints vs 2 of 10 without. The difference is within sample noise; no evidence that the hints help this 7B model on these tasks.

## How to reproduce

On a machine with Docker: check out e0bb96f and follow artifacts/run-autopilot-evals8.cmd (docs/commands/smoke-autopilot.md). About 7 hours on CPU with a 7B model.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/config_merge-r1-last-saved-file-of-failed-mission/config.py`: other evidence
- `artifacts/config_merge-r1-test-project-as-given/config.py`: other evidence
- `artifacts/config_merge-r1-test-project-as-given/test_config.py`: other evidence
- `artifacts/config_merge-r2-last-saved-file-of-failed-mission/config.py`: other evidence
- `artifacts/config_merge-r2-test-project-as-given/config.py`: other evidence
- `artifacts/config_merge-r2-test-project-as-given/test_config.py`: other evidence
- `artifacts/csv_line-r1-last-saved-file-of-failed-mission/parse.py`: other evidence
- `artifacts/csv_line-r1-test-project-as-given/parse.py`: other evidence
- `artifacts/csv_line-r1-test-project-as-given/test_parse.py`: other evidence
- `artifacts/csv_line-r2-last-saved-file-of-failed-mission/parse.py`: other evidence
- `artifacts/csv_line-r2-test-project-as-given/parse.py`: other evidence
- `artifacts/csv_line-r2-test-project-as-given/test_parse.py`: other evidence
- `artifacts/inventory-r1-last-saved-file-of-failed-mission/report.py`: other evidence
- `artifacts/inventory-r1-last-saved-file-of-failed-mission/store.py`: other evidence
- `artifacts/inventory-r1-test-project-as-given/report.py`: other evidence
- `artifacts/inventory-r1-test-project-as-given/store.py`: other evidence
- `artifacts/inventory-r1-test-project-as-given/test_shop.py`: other evidence
- `artifacts/inventory-r2-last-saved-file-of-failed-mission/report.py`: other evidence
- `artifacts/inventory-r2-last-saved-file-of-failed-mission/store.py`: other evidence
- `artifacts/inventory-r2-test-project-as-given/report.py`: other evidence
- `artifacts/inventory-r2-test-project-as-given/store.py`: other evidence
- `artifacts/inventory-r2-test-project-as-given/test_shop.py`: other evidence
- `artifacts/run-autopilot-evals8.cmd`: other evidence
- `artifacts/slugify-r1-last-saved-file-of-failed-mission/text.py`: other evidence
- `artifacts/slugify-r1-test-project-as-given/test_text.py`: other evidence
- `artifacts/slugify-r1-test-project-as-given/text.py`: other evidence
- `artifacts/two_bugs-r0-last-saved-file-of-failed-mission/stats.py`: other evidence
- `artifacts/two_bugs-r0-test-project-as-given/stats.py`: other evidence
- `artifacts/two_bugs-r0-test-project-as-given/test_stats.py`: other evidence
- `artifacts/two_files-r1-last-saved-file-of-failed-mission/util.py`: other evidence
- `artifacts/two_files-r1-test-project-as-given/app.py`: other evidence
- `artifacts/two_files-r1-test-project-as-given/test_app.py`: other evidence
- `artifacts/two_files-r1-test-project-as-given/util.py`: other evidence
- `artifacts/two_files-r2-last-saved-file-of-failed-mission/util.py`: other evidence
- `artifacts/two_files-r2-test-project-as-given/app.py`: other evidence
- `artifacts/two_files-r2-test-project-as-given/test_app.py`: other evidence
- `artifacts/two_files-r2-test-project-as-given/util.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ev8-e0bb96f/about.txt`: log of the run
- `logs/ev8-e0bb96f/ap-clone.log`: log of the run
- `logs/ev8-e0bb96f/ap-config.log`: log of the run
- `logs/ev8-e0bb96f/ap-done.txt`: log of the run
- `logs/ev8-e0bb96f/ap-env.log`: log of the run
- `logs/ev8-e0bb96f/ap-models.log`: log of the run
- `logs/ev8-e0bb96f/ap-ollama.log`: log of the run
- `logs/ev8-e0bb96f/ap-pull.log`: log of the run
- `logs/ev8-e0bb96f/ap-sha.txt`: log of the run
- `logs/ev8-e0bb96f/ap-stack.log`: log of the run
- `logs/ev8-e0bb96f/ap-up.log`: log of the run
- `logs/ev8-e0bb96f/ap-warm.err`: log of the run
- `logs/ev8-e0bb96f/ap-warm.log`: log of the run
- `logs/ev8-e0bb96f/ev8-calc-r0.log`: log of the run
- `logs/ev8-e0bb96f/ev8-config_merge-r1.log`: log of the run
- `logs/ev8-e0bb96f/ev8-config_merge-r2.log`: log of the run
- `logs/ev8-e0bb96f/ev8-csv_line-r1.log`: log of the run
- `logs/ev8-e0bb96f/ev8-csv_line-r2.log`: log of the run
- `logs/ev8-e0bb96f/ev8-intervals-r0.log`: log of the run
- `logs/ev8-e0bb96f/ev8-inventory-r1.log`: log of the run
- `logs/ev8-e0bb96f/ev8-inventory-r2.log`: log of the run
- `logs/ev8-e0bb96f/ev8-lru_cache-r0.log`: log of the run
- `logs/ev8-e0bb96f/ev8-off_by_one-r0.log`: log of the run
- `logs/ev8-e0bb96f/ev8-slugify-r1.log`: log of the run
- `logs/ev8-e0bb96f/ev8-slugify-r2.log`: log of the run
- `logs/ev8-e0bb96f/ev8-summary.txt`: log of the run
- `logs/ev8-e0bb96f/ev8-two_bugs-r0.log`: log of the run
- `logs/ev8-e0bb96f/ev8-two_files-r1.log`: log of the run
- `logs/ev8-e0bb96f/ev8-two_files-r2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/calc-r0/calc.py`: test project as it was given to the test
- `projects/input/calc-r0/test_calc.py`: test project as it was given to the test
- `projects/input/intervals-r0/ranges.py`: test project as it was given to the test
- `projects/input/intervals-r0/test_ranges.py`: test project as it was given to the test
- `projects/input/lru_cache-r0/cache.py`: test project as it was given to the test
- `projects/input/lru_cache-r0/test_cache.py`: test project as it was given to the test
- `projects/input/off_by_one-r0/seq.py`: test project as it was given to the test
- `projects/input/off_by_one-r0/test_seq.py`: test project as it was given to the test
- `projects/input/slugify-r2/test_text.py`: test project as it was given to the test
- `projects/input/slugify-r2/text.py`: test project as it was given to the test
- `projects/output/calc-r0/calc.py`: finished project after the run
- `projects/output/calc-r0/test_calc.py`: finished project after the run
- `projects/output/intervals-r0/ranges.py`: finished project after the run
- `projects/output/intervals-r0/test_ranges.py`: finished project after the run
- `projects/output/lru_cache-r0/cache.py`: finished project after the run
- `projects/output/lru_cache-r0/test_cache.py`: finished project after the run
- `projects/output/off_by_one-r0/seq.py`: finished project after the run
- `projects/output/off_by_one-r0/test_seq.py`: finished project after the run
- `projects/output/slugify-r2/test_text.py`: finished project after the run
- `projects/output/slugify-r2/text.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_193900Z_autopilot_e0bb96f`
