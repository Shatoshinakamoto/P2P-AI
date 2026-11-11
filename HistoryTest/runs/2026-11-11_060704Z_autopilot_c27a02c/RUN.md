# 2026-11-11_060704Z_autopilot_c27a02c — Autopilot eval baseline on the PC: five tasks, qwen2.5-coder:7b (c27a02c)

- **Date (UTC) / duration:** 2026-11-11T06:07:04Z / 4459.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** c27a02c / not recorded
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

First run of the Autopilot eval suite (deploy/autopilot_evals.py): five small Python projects, each with a bug and failing unit tests (calc, off_by_one, two_files, slugify, two_bugs). Autopilot must make the tests pass on its own. This is the baseline that later changes (constrained output, repo map, rollback, best-of-N) are compared with.

## How it was run

Batch script run-autopilot-evals.cmd on the PC (copy in artifacts/): one stack (Go gateway, Go node, sandbox, bundled CPU Ollama), then deploy/smoke_autopilot.py once per task with Auto-approve on and Auto Improve skipped. One log per task (logs/ev-c27a02c/ev-<task>.log) and ev-summary.txt. projects/input holds the test projects as given (fixtures of the tested commit); projects/output holds each with the changed file the smoke script read back from the node at the end (section evidence/final-<file> of the task log). The start time is approximate (stack start).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs (ev-*.log, ev-summary.txt) on the test PC, handed over in /mnt/project-files/history-in/autopilot/ev-c27a02c` on 2026-11-11T09:19:02Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All five missions ended completed with reason checks_passed. calc: 1 cycle, 281 s, 4 tool calls, 4564 tokens. off_by_one: 4 cycles, 972 s, 12 tool calls, 26145 tokens. two_files: 2 cycles, 552 s, 4 tool calls, 9303 tokens. slugify: 2 cycles, 281 s, 4 tool calls, 9956 tokens. two_bugs: 1 cycle, 847 s, 6 tool calls, 14047 tokens. No escalations. Counts are smoke checks: 19 of 20 per task, 95 of 100 in all. Re-checked in the cloud on 2026-11-11: the unit tests of every project in projects/input fail and those of the four projects in projects/output pass.

passed 95, failed 5, skipped 0; duration 4459.0 s.

## Failures and analysis

1) In every task the check 'event log: the hash chain verifies and the dossier names its head' failed with None values, which is why each task line in ev-summary.txt shows rc=1. Analysis: test-setup fault, not a product fault. The stack reused a p2p-ai/node:dev image with a newer smoke script than the gateway under test (c27a02c predates the signed event log, #263). Fixed in #286; the like-for-like repeat is the evals2 run on be60b4a. 2) two_files: the model made the tests pass by rewriting app.py and left the real bug in util.py (clamp) untouched. The goal allows that ('The bug is not necessarily in app.py'), but the smoke script only saved the file the task lists as changed (util.py), so the finished app.py is not in the logs and the finished project of this task can not be rebuilt. Its test project as given is in artifacts/. Follow-up: save every file of the finished project and report when a fix is outside the expected files.

## Verdict: partial

The five product results (missions completed, tests pass) are real for this commit, but one check per task failed because the test script was newer than the build under test, and one finished project is incomplete.

## How to reproduce

On a machine with Docker: check out c27a02c and run the steps of artifacts/run-autopilot-evals.cmd (see docs/commands/smoke-autopilot.md; SMOKE_EVAL selects the task). About 75 minutes on CPU with a 7B model.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/run-autopilot-evals.cmd`: other evidence
- `artifacts/two_files-test-project-as-given/app.py`: other evidence
- `artifacts/two_files-test-project-as-given/test_app.py`: other evidence
- `artifacts/two_files-test-project-as-given/util.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ev-c27a02c/about.txt`: log of the run
- `logs/ev-c27a02c/ev-calc.log`: log of the run
- `logs/ev-c27a02c/ev-off_by_one.log`: log of the run
- `logs/ev-c27a02c/ev-slugify.log`: log of the run
- `logs/ev-c27a02c/ev-summary.txt`: log of the run
- `logs/ev-c27a02c/ev-two_bugs.log`: log of the run
- `logs/ev-c27a02c/ev-two_files.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/calc/calc.py`: test project as it was given to the test
- `projects/input/calc/test_calc.py`: test project as it was given to the test
- `projects/input/off_by_one/seq.py`: test project as it was given to the test
- `projects/input/off_by_one/test_seq.py`: test project as it was given to the test
- `projects/input/slugify/test_text.py`: test project as it was given to the test
- `projects/input/slugify/text.py`: test project as it was given to the test
- `projects/input/two_bugs/stats.py`: test project as it was given to the test
- `projects/input/two_bugs/test_stats.py`: test project as it was given to the test
- `projects/output/calc/calc.py`: finished project after the run
- `projects/output/calc/test_calc.py`: finished project after the run
- `projects/output/off_by_one/seq.py`: finished project after the run
- `projects/output/off_by_one/test_seq.py`: finished project after the run
- `projects/output/slugify/test_text.py`: finished project after the run
- `projects/output/slugify/text.py`: finished project after the run
- `projects/output/two_bugs/stats.py`: finished project after the run
- `projects/output/two_bugs/test_stats.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_060704Z_autopilot_c27a02c`
