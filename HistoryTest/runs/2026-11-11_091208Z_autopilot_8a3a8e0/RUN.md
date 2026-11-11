# 2026-11-11_091208Z_autopilot_8a3a8e0 — Autopilot eval tasks are sound (fail as shipped, pass with the reference fix)

- **Date (UTC) / duration:** 2026-11-11T09:12:08Z / 0.5 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve
- **Commit / branch / PR:** 8a3a8e0766db49a12419e2e969079ca35933c626 / claude/project-thread-nnbpxn
- **Area / components under test:** autopilot (eval test)
- **Machine:** cloud container

## What was tested and why

The benchmark tasks Autopilot is measured with (deploy/autopilot_evals.py). A task is only useful when its unit tests fail as shipped and pass after a correct fix. This run checks that for the five tasks that carry a reference fix: inventory, lru_cache, csv_line, intervals, config_merge.

## How it was run

scripts/check_autopilot_evals.py writes each project to a temporary folder, runs its unit tests (must fail), applies the reference fix, runs them again (must pass) and checks that the fix only touches the files the task names. projects/input holds each test project exactly as a model receives it; projects/output holds it with the reference fix applied; projects/diff.patch is the fix. The reference fix is written by hand, it is not the output of a model. The five older tasks (calc, off_by_one, two_files, slugify, two_bugs) have no reference fix; their test projects are kept under artifacts/.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Counts are eval tasks: 5 checked and sound, 5 skipped because they have no reference fix.

passed 5, failed 0, skipped 5; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/check_autopilot_evals.py

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/eval-projects-without-reference-fix/calc/calc.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/calc/test_calc.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/off_by_one/seq.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/off_by_one/test_seq.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/slugify/test_text.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/slugify/text.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/two_bugs/stats.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/two_bugs/test_stats.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/two_files/app.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/two_files/test_app.py`: other evidence
- `artifacts/eval-projects-without-reference-fix/two_files/util.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/config_merge/config.py`: test project as it was given to the test
- `projects/input/config_merge/test_config.py`: test project as it was given to the test
- `projects/input/csv_line/parse.py`: test project as it was given to the test
- `projects/input/csv_line/test_parse.py`: test project as it was given to the test
- `projects/input/intervals/ranges.py`: test project as it was given to the test
- `projects/input/intervals/test_ranges.py`: test project as it was given to the test
- `projects/input/inventory/report.py`: test project as it was given to the test
- `projects/input/inventory/store.py`: test project as it was given to the test
- `projects/input/inventory/test_shop.py`: test project as it was given to the test
- `projects/input/lru_cache/cache.py`: test project as it was given to the test
- `projects/input/lru_cache/test_cache.py`: test project as it was given to the test
- `projects/output/config_merge/config.py`: finished project after the run
- `projects/output/config_merge/test_config.py`: finished project after the run
- `projects/output/csv_line/parse.py`: finished project after the run
- `projects/output/csv_line/test_parse.py`: finished project after the run
- `projects/output/intervals/ranges.py`: finished project after the run
- `projects/output/intervals/test_ranges.py`: finished project after the run
- `projects/output/inventory/report.py`: finished project after the run
- `projects/output/inventory/store.py`: finished project after the run
- `projects/output/inventory/test_shop.py`: finished project after the run
- `projects/output/lru_cache/cache.py`: finished project after the run
- `projects/output/lru_cache/test_cache.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_091208Z_autopilot_8a3a8e0`
