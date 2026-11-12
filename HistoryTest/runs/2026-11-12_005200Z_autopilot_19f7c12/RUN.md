# 2026-11-12_005200Z_autopilot_19f7c12 — Autopilot eval round 6 on the PC: ten tasks with find_definition, workspace_diff and rollback of broken files, qwen2.5-c

- **Date (UTC) / duration:** 2026-11-12T00:52:00Z / 14040.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** 19f7c12 / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

All ten Autopilot eval tasks after #334 (per-mission max_minutes), #338 (work runs told to use find_definition), #339 (workspace_diff tool) and #340 (a test module that cannot load ranks worst so rollback undoes it; tasks_retried in the smoke check). Round 5 passed six of ten and left two tasks with files that do not parse.

## How it was run

Batch script run-autopilot-evals6.cmd on the PC (copy in artifacts/), queued behind the toolkit round by run-chain7.cmd: one stack built from the bundle, deploy/smoke_autopilot.py once per task in the order calc, off_by_one, two_files, slugify, two_bugs, inventory, lru_cache, csv_line, intervals, config_merge. qwen2.5-coder:7b on CPU in the bundled Ollama container, Auto-approve on (throw-away stack), Auto Improve skipped, per task wait 3600 s, so the smoke script set max_minutes 55. Logs under logs/ev6-19f7c12/. projects/input and projects/output hold the six passed tasks; artifacts/ holds, for each failed task, the test project as given and the last saved files. Start time approximate (about 00:52Z), end 04:46Z.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs on the test PC, handed over in /mnt/project-files/history-in/autopilot/ev6-19f7c12` on 2026-11-12T06:10:19Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Six of ten missions passed: calc 1 cycle, off_by_one 4, two_bugs 3, inventory 9 (failed in rounds 4 and 5), lru_cache 2, intervals 1. Four failed: two_files 12 cycles 2397 s (passed in round 5), slugify, csv_line and config_merge at max_cycles 6. Smoke checks 180 of 200 (round 5: 177); the check 'finished tasks are never lost' now passes on every task. Every final file of the failed tasks parses (round 5: two did not). The write guard refused two writes that would not parse (text_breaks_syntax=2, csv_line). The model called find_definition and workspace_diff in the failed tasks (two_files: find_definition led it to util.py, but its clamp fix stays wrong: max(low, min(x, low))).

passed 180, failed 20, skipped 0; duration 14040.0 s.

## Failures and analysis

No product or harness fault found. All four failures are logic errors by the 7B model: two_files clamp returns low instead of high; slugify drops punctuation wrongly; csv_line drops doubled quotes; config_merge still shares nested dicts with its input. The pass set changed between rounds 5 and 6 (two_files out, inventory in) with the same count, so single samples are noisy; repeated samples per task would be needed to measure small effects.

## Verdict: partial

Six of ten, same count as round 5; no broken files left and no false smoke failures. Single sample per task.

## How to reproduce

On a machine with Docker: check out 19f7c12 and follow artifacts/run-autopilot-evals6.cmd (docs/commands/smoke-autopilot.md). About 4 hours on CPU with a 7B model.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/config_merge-last-saved-file-of-failed-mission/config.py`: other evidence
- `artifacts/config_merge-test-project-as-given/config.py`: other evidence
- `artifacts/config_merge-test-project-as-given/test_config.py`: other evidence
- `artifacts/csv_line-last-saved-file-of-failed-mission/parse.py`: other evidence
- `artifacts/csv_line-test-project-as-given/parse.py`: other evidence
- `artifacts/csv_line-test-project-as-given/test_parse.py`: other evidence
- `artifacts/run-autopilot-evals6.cmd`: other evidence
- `artifacts/slugify-last-saved-file-of-failed-mission/text.py`: other evidence
- `artifacts/slugify-test-project-as-given/test_text.py`: other evidence
- `artifacts/slugify-test-project-as-given/text.py`: other evidence
- `artifacts/two_files-last-saved-file-of-failed-mission/util.py`: other evidence
- `artifacts/two_files-test-project-as-given/app.py`: other evidence
- `artifacts/two_files-test-project-as-given/test_app.py`: other evidence
- `artifacts/two_files-test-project-as-given/util.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ev6-19f7c12/about.txt`: log of the run
- `logs/ev6-19f7c12/ap-env.log`: log of the run
- `logs/ev6-19f7c12/ap-models.log`: log of the run
- `logs/ev6-19f7c12/chain7-done.txt`: log of the run
- `logs/ev6-19f7c12/ev6-calc.log`: log of the run
- `logs/ev6-19f7c12/ev6-config_merge.log`: log of the run
- `logs/ev6-19f7c12/ev6-csv_line.log`: log of the run
- `logs/ev6-19f7c12/ev6-intervals.log`: log of the run
- `logs/ev6-19f7c12/ev6-inventory.log`: log of the run
- `logs/ev6-19f7c12/ev6-lru_cache.log`: log of the run
- `logs/ev6-19f7c12/ev6-off_by_one.log`: log of the run
- `logs/ev6-19f7c12/ev6-slugify.log`: log of the run
- `logs/ev6-19f7c12/ev6-stack.log`: log of the run
- `logs/ev6-19f7c12/ev6-summary.txt`: log of the run
- `logs/ev6-19f7c12/ev6-two_bugs.log`: log of the run
- `logs/ev6-19f7c12/ev6-two_files.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/calc/calc.py`: test project as it was given to the test
- `projects/input/calc/test_calc.py`: test project as it was given to the test
- `projects/input/intervals/ranges.py`: test project as it was given to the test
- `projects/input/intervals/test_ranges.py`: test project as it was given to the test
- `projects/input/inventory/report.py`: test project as it was given to the test
- `projects/input/inventory/store.py`: test project as it was given to the test
- `projects/input/inventory/test_shop.py`: test project as it was given to the test
- `projects/input/lru_cache/cache.py`: test project as it was given to the test
- `projects/input/lru_cache/test_cache.py`: test project as it was given to the test
- `projects/input/off_by_one/seq.py`: test project as it was given to the test
- `projects/input/off_by_one/test_seq.py`: test project as it was given to the test
- `projects/input/two_bugs/stats.py`: test project as it was given to the test
- `projects/input/two_bugs/test_stats.py`: test project as it was given to the test
- `projects/output/calc/calc.py`: finished project after the run
- `projects/output/calc/test_calc.py`: finished project after the run
- `projects/output/intervals/ranges.py`: finished project after the run
- `projects/output/intervals/test_ranges.py`: finished project after the run
- `projects/output/inventory/report.py`: finished project after the run
- `projects/output/inventory/store.py`: finished project after the run
- `projects/output/inventory/test_shop.py`: finished project after the run
- `projects/output/lru_cache/cache.py`: finished project after the run
- `projects/output/lru_cache/test_cache.py`: finished project after the run
- `projects/output/off_by_one/seq.py`: finished project after the run
- `projects/output/off_by_one/test_seq.py`: finished project after the run
- `projects/output/two_bugs/stats.py`: finished project after the run
- `projects/output/two_bugs/test_stats.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_005200Z_autopilot_19f7c12`
