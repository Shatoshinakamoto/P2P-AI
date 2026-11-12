# 2026-11-11_192300Z_autopilot_c726091 — Autopilot eval round 5 on the PC: all ten tasks with the import-reach hint, qwen2.5-coder:7b (c726091)

- **Date (UTC) / duration:** 2026-11-11T19:23:00Z / 17280.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** c726091 / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

All ten Autopilot eval tasks on one build after the import-reach hint (#323: the plan lists the files the failing tests reach through imports, aimed at two_files) and the smoke script's write-guard counters (#320). Round 4 passed five of ten; two_files failed because the model never edited util.py.

## How it was run

Batch script run-autopilot-evals5.cmd on the PC (copy in artifacts/): one stack, deploy/smoke_autopilot.py once per task in the order calc, off_by_one, two_files, slugify, two_bugs, inventory, lru_cache, csv_line, intervals, config_merge. Model qwen2.5-coder:7b on CPU in the bundled Ollama container, Auto-approve on (throw-away stack), Auto Improve skipped, per task wait 3600 s (SMOKE_AP_TIMEOUT_S). Logs per task, ev5-summary.txt and the stack log are under logs/ev5-c726091/. projects/input and projects/output hold the six passed tasks (fixtures of the tested commit and the final files the smoke script read back); artifacts/ holds, for each failed task, the test project as given and the last saved files. Start time approximate (about 19:23Z), end 00:11Z.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs on the test PC, handed over in /mnt/project-files/history-in/autopilot/ev5-c726091` on 2026-11-12T00:48:15Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Six of ten missions passed: calc 1 cycle 271 s; off_by_one 2 cycles 356 s; two_files 11 cycles 2537 s (failed in round 4); two_bugs 2 cycles; lru_cache 12 cycles; intervals 1 cycle. Four failed: slugify was still running at cycle 22 when the 3602 s wait ended; inventory, csv_line and config_merge stopped at max_cycles 6. Smoke checks 177 of 200. Write guard counters: cleaned=2 once (two_files), text_breaks_syntax=0 and edit_breaks_syntax=0 in every run. Many slugify runs made no tool call at all (text_calls=0, nudged=4). Compared with round 4 (five of ten): two_files now passes; the four other failures are the same tasks.

passed 177, failed 23, skipped 0; duration 17280.0 s.

## Failures and analysis

Two harness or product faults, fixed after this run in commit 0820222 (cloud run 2026-11-12_004627Z_autopilot_0820222): (1) inventory ended with report.py written on one line and config_merge with config.py holding only '<updated_content>'. The write guard's quick Python check did not catch either, and the rollback kept them because a test module that cannot be imported scored as one failing test, which can rank better than the honest failures it replaced. Now such a result ranks worst and is undone. (2) The smoke check 'finished tasks are never lost' failed on slugify, inventory and csv_line because best-of-N puts a done task back after a rollback undid it (by design); the mission now reports tasks_retried and the smoke script counts it. The other failed checks of the failed tasks (completed state, dossier, event-log head, re-run) follow from no completion dossier existing. Remaining failures are the model's logic limits at 7B: slugify returns '' for 'Hi, there!', csv_line drops doubled quotes, inventory and config_merge broken files (see above).

## Verdict: partial

Six of ten tasks, one more than round 4; two faults found and fixed. Single sample per task.

## How to reproduce

On a machine with Docker: check out c726091 and follow artifacts/run-autopilot-evals5.cmd (docs/commands/smoke-autopilot.md). About 4.8 hours on CPU with a 7B model.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/config_merge-last-saved-file-of-failed-mission/config.py`: other evidence
- `artifacts/config_merge-test-project-as-given/config.py`: other evidence
- `artifacts/config_merge-test-project-as-given/test_config.py`: other evidence
- `artifacts/csv_line-last-saved-file-of-failed-mission/parse.py`: other evidence
- `artifacts/csv_line-test-project-as-given/parse.py`: other evidence
- `artifacts/csv_line-test-project-as-given/test_parse.py`: other evidence
- `artifacts/inventory-last-saved-file-of-failed-mission/report.py`: other evidence
- `artifacts/inventory-last-saved-file-of-failed-mission/store.py`: other evidence
- `artifacts/inventory-test-project-as-given/report.py`: other evidence
- `artifacts/inventory-test-project-as-given/store.py`: other evidence
- `artifacts/inventory-test-project-as-given/test_shop.py`: other evidence
- `artifacts/run-autopilot-evals5.cmd`: other evidence
- `artifacts/slugify-last-saved-file-of-failed-mission/text.py`: other evidence
- `artifacts/slugify-test-project-as-given/test_text.py`: other evidence
- `artifacts/slugify-test-project-as-given/text.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ev5-c726091/about.txt`: log of the run
- `logs/ev5-c726091/ap-env.log`: log of the run
- `logs/ev5-c726091/ap-models.log`: log of the run
- `logs/ev5-c726091/chain6-done.txt`: log of the run
- `logs/ev5-c726091/ev5-calc.log`: log of the run
- `logs/ev5-c726091/ev5-config_merge.log`: log of the run
- `logs/ev5-c726091/ev5-csv_line.log`: log of the run
- `logs/ev5-c726091/ev5-intervals.log`: log of the run
- `logs/ev5-c726091/ev5-inventory.log`: log of the run
- `logs/ev5-c726091/ev5-lru_cache.log`: log of the run
- `logs/ev5-c726091/ev5-off_by_one.log`: log of the run
- `logs/ev5-c726091/ev5-slugify.log`: log of the run
- `logs/ev5-c726091/ev5-stack.log`: log of the run
- `logs/ev5-c726091/ev5-summary.txt`: log of the run
- `logs/ev5-c726091/ev5-two_bugs.log`: log of the run
- `logs/ev5-c726091/ev5-two_files.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/calc/calc.py`: test project as it was given to the test
- `projects/input/calc/test_calc.py`: test project as it was given to the test
- `projects/input/intervals/ranges.py`: test project as it was given to the test
- `projects/input/intervals/test_ranges.py`: test project as it was given to the test
- `projects/input/lru_cache/cache.py`: test project as it was given to the test
- `projects/input/lru_cache/test_cache.py`: test project as it was given to the test
- `projects/input/off_by_one/seq.py`: test project as it was given to the test
- `projects/input/off_by_one/test_seq.py`: test project as it was given to the test
- `projects/input/two_bugs/stats.py`: test project as it was given to the test
- `projects/input/two_bugs/test_stats.py`: test project as it was given to the test
- `projects/input/two_files/app.py`: test project as it was given to the test
- `projects/input/two_files/test_app.py`: test project as it was given to the test
- `projects/input/two_files/util.py`: test project as it was given to the test
- `projects/output/calc/calc.py`: finished project after the run
- `projects/output/calc/test_calc.py`: finished project after the run
- `projects/output/intervals/ranges.py`: finished project after the run
- `projects/output/intervals/test_ranges.py`: finished project after the run
- `projects/output/lru_cache/cache.py`: finished project after the run
- `projects/output/lru_cache/test_cache.py`: finished project after the run
- `projects/output/off_by_one/seq.py`: finished project after the run
- `projects/output/off_by_one/test_seq.py`: finished project after the run
- `projects/output/two_bugs/stats.py`: finished project after the run
- `projects/output/two_bugs/test_stats.py`: finished project after the run
- `projects/output/two_files/app.py`: finished project after the run
- `projects/output/two_files/test_app.py`: finished project after the run
- `projects/output/two_files/util.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192300Z_autopilot_c726091`
