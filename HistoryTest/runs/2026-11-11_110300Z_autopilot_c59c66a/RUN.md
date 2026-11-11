# 2026-11-11_110300Z_autopilot_c59c66a — Autopilot eval round 3 on the PC: five harder tasks, qwen2.5-coder:7b (c59c66a)

- **Date (UTC) / duration:** 2026-11-11T11:03:00Z / 9840.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** c59c66a66562b2191a9332b81217908ed15ccdbc / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Third run of the Autopilot eval suite, on the five harder tasks added in #288 (inventory, lru_cache, csv_line, intervals, config_merge), which have reference fixes and were chosen so that a 7B model does not solve all of them. Same stack and model as round 2.

## How it was run

Batch script run-autopilot-evals3.cmd on the PC (copy in artifacts/), run through run-chain4.cmd right after round 2: one stack, deploy/smoke_autopilot.py once per task, Auto-approve on, Auto Improve skipped. Logs per task, summary and the stack logs are under logs/ev3-c59c66a/. projects/input and projects/output hold the two passed tasks (fixtures of the tested commit and the file the smoke script read back at the end). For the three failed tasks artifacts/ holds the test project as given and the last file the smoke script saved. Reference fixes are not part of this record: they are in the run that checks the eval tasks (area autopilot, 2026-11-11_091208Z).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs on the test PC, handed over in /mnt/project-files/history-in/autopilot/ev3-c59c66a` on 2026-11-11T14:07:18Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Two of five missions passed: inventory 4 cycles, 1028 s, 23327 tokens, 10 tool calls; intervals 4 cycles, 1015 s, 36912 tokens, 12 tool calls. Three failed: lru_cache stopped at max_cycles 6 after 1690 s (test module import error left in the final file); csv_line was still running at cycle 14 when the 3600 s task limit ended it (test_escaped_quote failing); config_merge stopped at max_cycles 6 after 1422 s (test_result_is_separate failing, the merge still changed its input). Smoke checks 81 of 100 (20, 14, 14, 19, 14). Together with round 2 the 7B model solves about half of the tasks. Plan output was clean in all five (bad_json 0, no_json 0, plan_format_fallback 0); rollback and snapshots worked (rolled_back 1, 4, 2, 1, 2; rollback_unavailable, snapshot_failed, rollback_failed all 0); candidates tried 1, 3, 8, 2, 2; the sandbox image was verified as debian 12 on the passing tasks and not reported on the failing ones.

passed 81, failed 19, skipped 0; duration 9840.0 s.

## Failures and analysis

These are model failures on harder tasks, not gateway faults: the missions ran, rolled back and stopped as designed. Open questions for the next change: (1) the check 'tasks_done never went down' failed on four tasks with the same tuple every cycle, also on the passed task intervals, so it looks like a test-script check that does not suit missions whose task list the model rewrites, not a product regression: needs a look; (2) csv_line spent 14 cycles with 8 candidates and did not finish within an hour, so a wall-clock budget per mission with a clear stop reason would help; (3) lru_cache and config_merge show the model repeating the same wrong idea after rollback; a hint built from the failing test text (already given in the plan) is not enough for a 7B model. One run per task: no claim about luck versus design.

## Verdict: partial

Two of five passed on tasks chosen to be hard; failures are model limits and one open check problem, runs are single samples.

## How to reproduce

On a machine with Docker: check out c59c66a and follow artifacts/run-autopilot-evals3.cmd (docs/commands/smoke-autopilot.md; SMOKE_EVAL selects the task). About 2.7 hours on CPU with a 7B model.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/config_merge-last-saved-file-of-failed-mission/config.py`: other evidence
- `artifacts/config_merge-test-project-as-given/config.py`: other evidence
- `artifacts/config_merge-test-project-as-given/test_config.py`: other evidence
- `artifacts/csv_line-last-saved-file-of-failed-mission/parse.py`: other evidence
- `artifacts/csv_line-test-project-as-given/parse.py`: other evidence
- `artifacts/csv_line-test-project-as-given/test_parse.py`: other evidence
- `artifacts/lru_cache-last-saved-file-of-failed-mission/cache.py`: other evidence
- `artifacts/lru_cache-test-project-as-given/cache.py`: other evidence
- `artifacts/lru_cache-test-project-as-given/test_cache.py`: other evidence
- `artifacts/run-autopilot-evals3.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ev3-c59c66a/about.txt`: log of the run
- `logs/ev3-c59c66a/ap-clone.log`: log of the run
- `logs/ev3-c59c66a/ap-config.log`: log of the run
- `logs/ev3-c59c66a/ap-done.txt`: log of the run
- `logs/ev3-c59c66a/ap-env.log`: log of the run
- `logs/ev3-c59c66a/ap-models.log`: log of the run
- `logs/ev3-c59c66a/ap-ollama.log`: log of the run
- `logs/ev3-c59c66a/ap-pull.log`: log of the run
- `logs/ev3-c59c66a/ap-sha.txt`: log of the run
- `logs/ev3-c59c66a/ap-stack.log`: log of the run
- `logs/ev3-c59c66a/ap-up.log`: log of the run
- `logs/ev3-c59c66a/ap-warm.log`: log of the run
- `logs/ev3-c59c66a/ev3-config_merge.log`: log of the run
- `logs/ev3-c59c66a/ev3-csv_line.log`: log of the run
- `logs/ev3-c59c66a/ev3-intervals.log`: log of the run
- `logs/ev3-c59c66a/ev3-inventory.log`: log of the run
- `logs/ev3-c59c66a/ev3-lru_cache.log`: log of the run
- `logs/ev3-c59c66a/ev3-summary.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/intervals/ranges.py`: test project as it was given to the test
- `projects/input/intervals/test_ranges.py`: test project as it was given to the test
- `projects/input/inventory/report.py`: test project as it was given to the test
- `projects/input/inventory/store.py`: test project as it was given to the test
- `projects/input/inventory/test_shop.py`: test project as it was given to the test
- `projects/output/intervals/ranges.py`: finished project after the run
- `projects/output/intervals/test_ranges.py`: finished project after the run
- `projects/output/inventory/report.py`: finished project after the run
- `projects/output/inventory/store.py`: finished project after the run
- `projects/output/inventory/test_shop.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_110300Z_autopilot_c59c66a`
