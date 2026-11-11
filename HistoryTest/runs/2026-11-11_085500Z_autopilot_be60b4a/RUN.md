# 2026-11-11_085500Z_autopilot_be60b4a — Autopilot eval round 2 on the PC: five tasks, qwen2.5-coder:7b (be60b4a)

- **Date (UTC) / duration:** 2026-11-11T08:55:00Z / 7020.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** be60b4a / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Second run of the Autopilot eval suite, on the same five tasks and the same model as the baseline (c27a02c), after the changes of #274 to #285: constrained JSON output for plans, repo map in the plan prompt, rollback to the best snapshot, best-of-N candidates and more run tools (diagnostics, git tools, run_python). The goal is to see whether they help a 7B model. #286 also fixed the stale-image mix that broke the baseline's event-log check, so this is the first like-for-like run.

## How it was run

Batch script run-autopilot-evals2.cmd on the PC (copy in artifacts/), run through run-chain3.cmd: one stack (Go gateway, Go node, sandbox, bundled CPU Ollama), then deploy/smoke_autopilot.py once per task with Auto-approve on, Auto Improve skipped, run --build so the test image matches the checkout. One log per task (logs/ev2-be60b4a/ev2-<task>.log), ev2-summary.txt and the stack log. projects/input and projects/output hold the three passed tasks (fixtures of the tested commit; the file the smoke script read back from the node at the end). For the two failed tasks artifacts/ holds the test project as given and the last file the smoke script saved.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs on the test PC, handed over in /mnt/project-files/history-in/autopilot/ev2-be60b4a` on 2026-11-11T13:43:56Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Three of five missions passed: calc 1 cycle, 268 s, 4757 tokens; off_by_one 4 cycles, 863 s, 23944 tokens (baseline 972 s, 26145 tokens); two_bugs 2 cycles, 394 s, 10885 tokens (baseline 1 cycle, 847 s). Two failed: two_files stopped at max_cycles 12 after 3178 s; slugify stopped at max_cycles 6 after 1050 s (baseline: both passed in 2 cycles). Smoke checks: 20/20 for the three passes, 15/20 and 14/20 for the failures, 89 of 100 in all. The event-log hash chain check now passes (chain_ok true) on the failed tasks too, so the stale-image fault of the baseline is gone. Plan output was clean in all five (bad_json 0, no_json 0, plan_format_fallback 0). Snapshots worked: snapshot_saved 1 to 2 per task, rolled_back 5 (two_files) and 4 (slugify), candidates tried 6 and 3, rollback_unavailable 0, snapshot_failed 0, rollback_failed 0. Passing runs had tool.text_calls 2 to 6 and run.nudged 2 to 4 per agent run; the sandbox image was verified as linux debian 12 on the passing tasks and not reported on the failing ones.

passed 89, failed 11, skipped 0; duration 7020.0 s.

## Failures and analysis

Both failures are the model writing broken files, not a gateway fault: in two_files the final app.py contained the two characters backslash-n as literal text (SyntaxError, from a write_file whose content had escaped newlines); in slugify text.py had an IndentationError. Rollback restored the best snapshot several times, but the model kept producing the same kind of broken write, so the mission ran out of cycles; tasks_done went (3,2,1) five times in slugify. Product questions this raises: (1) a write that turns a file that compiled into one that does not should be refused or rolled back at once, not after the checks; the lint gate of the edit toolkit (#290 and later) covers replace_in_file and apply_patch but this run used write_file; (2) literal backslash-n in write_file content is a known small-model failure and can be normalised or rejected; (3) with only 12 and 6 cycles spent, best-of-N spent them on candidates of the same broken kind. Not analysed further here. Not a regression proof either way: one run per task, so the baseline pass and this failure may differ by luck as well as by the changes.

## Verdict: partial

Three of five passed (baseline five of five); the two failures need a follow-up, and the runs are single samples.

## How to reproduce

On a machine with Docker: check out be60b4a and follow artifacts/run-autopilot-evals2.cmd (docs/commands/smoke-autopilot.md; SMOKE_EVAL selects the task). About 2 hours on CPU with a 7B model.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/run-autopilot-evals2.cmd`: other evidence
- `artifacts/slugify-last-saved-file-of-failed-mission/text.py`: other evidence
- `artifacts/slugify-test-project-as-given/test_text.py`: other evidence
- `artifacts/slugify-test-project-as-given/text.py`: other evidence
- `artifacts/two_files-last-saved-file-of-failed-mission/util.py`: other evidence
- `artifacts/two_files-test-project-as-given/app.py`: other evidence
- `artifacts/two_files-test-project-as-given/test_app.py`: other evidence
- `artifacts/two_files-test-project-as-given/util.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ev2-be60b4a/about.txt`: log of the run
- `logs/ev2-be60b4a/ev2-calc.log`: log of the run
- `logs/ev2-be60b4a/ev2-off_by_one.log`: log of the run
- `logs/ev2-be60b4a/ev2-slugify.log`: log of the run
- `logs/ev2-be60b4a/ev2-stack.log`: log of the run
- `logs/ev2-be60b4a/ev2-summary.txt`: log of the run
- `logs/ev2-be60b4a/ev2-two_bugs.log`: log of the run
- `logs/ev2-be60b4a/ev2-two_files.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/calc/calc.py`: test project as it was given to the test
- `projects/input/calc/test_calc.py`: test project as it was given to the test
- `projects/input/off_by_one/seq.py`: test project as it was given to the test
- `projects/input/off_by_one/test_seq.py`: test project as it was given to the test
- `projects/input/two_bugs/stats.py`: test project as it was given to the test
- `projects/input/two_bugs/test_stats.py`: test project as it was given to the test
- `projects/output/calc/calc.py`: finished project after the run
- `projects/output/calc/test_calc.py`: finished project after the run
- `projects/output/off_by_one/seq.py`: finished project after the run
- `projects/output/off_by_one/test_seq.py`: finished project after the run
- `projects/output/two_bugs/stats.py`: finished project after the run
- `projects/output/two_bugs/test_stats.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_085500Z_autopilot_be60b4a`
