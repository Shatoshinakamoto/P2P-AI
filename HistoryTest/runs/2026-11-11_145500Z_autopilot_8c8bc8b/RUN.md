# 2026-11-11_145500Z_autopilot_8c8bc8b — Autopilot eval round 4 on the PC: all ten tasks with the write guard, qwen2.5-coder:7b (8c8bc8b)

- **Date (UTC) / duration:** 2026-11-11T14:55:00Z / 12540.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** 8c8bc8b19cdc993b650c4edda15ee265c3056756 / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

First run of all ten Autopilot eval tasks on one build, after the toolkit thread's write guard (#311: literal backslash-n repaired before approval, writes that would not parse refused) and the smoke fix for noop re-marks (#309). Rounds 2 and 3 had split the tasks over two builds; the two round-2 failures were broken file writes, which the guard targets.

## How it was run

Batch script run-autopilot-evals4.cmd on the PC (copy in artifacts/): one stack, deploy/smoke_autopilot.py once per task in the order calc, off_by_one, two_files, slugify, two_bugs, inventory, lru_cache, csv_line, intervals, config_merge. Auto-approve on, Auto Improve skipped, per task limit one hour. Logs per task, ev4-summary.txt and the stack log are under logs/ev4-8c8bc8b/. projects/input and projects/output hold the five passed tasks (fixtures of the tested commit and the file the smoke script read back at the end); artifacts/ holds, for each failed task, the test project as given and the last saved file. Start time approximate; run on the PC with the write guard on by default (compose passes GATEWAY_AGENT_WRITE_GUARD, default true).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs on the test PC, handed over in /mnt/project-files/history-in/autopilot/ev4-8c8bc8b` on 2026-11-11T18:46:32Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Five of ten missions passed: calc 1 cycle, 249 s; off_by_one 3 cycles, 662 s; two_bugs 4 cycles, 772 s; lru_cache 3 cycles, 786 s; intervals 2 cycles, 669 s (tokens 5039, 19867, 26154, 28789, 14757). Five failed: two_files was still running at cycle 16 when the one hour limit ended it; slugify, inventory, csv_line and config_merge stopped at max_cycles 6. Smoke checks 174 of 200 (the failed tasks fail the dossier and event-log head checks only because no completion dossier exists). Rollback worked (rolled_back 0 to 4 per task, no unavailable, failed or snapshot errors); candidates up to 9 (two_files). Compared with rounds 2 and 3: the easy five 3 of 5 again (two_files and slugify fail, but with wrong logic, not with broken files) and the hard five 2 of 5 (lru_cache and intervals pass this time, inventory fails).

passed 174, failed 26, skipped 0; duration 12540.0 s.

## Failures and analysis

No failure is a broken file any more: the final files of all failed tasks parse and the failing tests are plain logic errors. two_files: the model keeps rewriting app.py and never fixes clamp in util.py (test_high gets 0 instead of 10). slugify: strips nothing ('--a---b--' for '  a   b  '). inventory: report still lists a sold-out item. csv_line: doubled quotes are dropped instead of kept as one quote. config_merge: the merge still changes its input (base db.port 5 instead of 1). These are the model's limits at 7B on CPU. The saved logs hold no tool.cleaned, text_breaks_syntax or edit_breaks_syntax event (the smoke script saves only the last agent run's events), so this record can not say whether the guard fired during the run; it can only say that no broken file was left at the end. A counter for guard events in the smoke script's INFO lines would settle that.

## Verdict: partial

Five of ten tasks, the same pass rate as rounds 2 and 3 together, but the failure mode changed from broken files to wrong logic. Single sample per task.

## How to reproduce

On a machine with Docker: check out 8c8bc8b and follow artifacts/run-autopilot-evals4.cmd (docs/commands/smoke-autopilot.md). About 3.5 hours on CPU with a 7B model.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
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
- `artifacts/run-autopilot-evals4.cmd`: other evidence
- `artifacts/slugify-last-saved-file-of-failed-mission/text.py`: other evidence
- `artifacts/slugify-test-project-as-given/test_text.py`: other evidence
- `artifacts/slugify-test-project-as-given/text.py`: other evidence
- `artifacts/two_files-last-saved-file-of-failed-mission/util.py`: other evidence
- `artifacts/two_files-test-project-as-given/app.py`: other evidence
- `artifacts/two_files-test-project-as-given/test_app.py`: other evidence
- `artifacts/two_files-test-project-as-given/util.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ev4-8c8bc8b/about.txt`: log of the run
- `logs/ev4-8c8bc8b/ap-env.log`: log of the run
- `logs/ev4-8c8bc8b/ap-models.log`: log of the run
- `logs/ev4-8c8bc8b/chain5-done.txt`: log of the run
- `logs/ev4-8c8bc8b/ev4-calc.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-config_merge.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-csv_line.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-intervals.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-inventory.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-lru_cache.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-off_by_one.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-slugify.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-stack.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-summary.txt`: log of the run
- `logs/ev4-8c8bc8b/ev4-two_bugs.log`: log of the run
- `logs/ev4-8c8bc8b/ev4-two_files.log`: log of the run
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
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_145500Z_autopilot_8c8bc8b`
