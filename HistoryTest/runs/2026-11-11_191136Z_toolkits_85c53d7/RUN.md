# 2026-11-11_191136Z_toolkits_85c53d7 — diagnostics through the real sandbox runner code: all seven checker programs accepted and run, the old size refused

- **Date (UTC) / duration:** 2026-11-11T19:11:36Z / 1.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 85c53d7cd06125ed76a81f34355802ebb442fd94 / claude/project-thread-zbymsc
- **Area / components under test:** toolkits (integration test)
- **Machine:** cloud container

## What was tested and why

The fault found on the PC (main c61c989): the sandbox runner refused the diagnostics step with invalid_argument, because the checker program, sent as one argument, was 6019 bytes and a runner accepts 4096. This run gives the node module's real runner code (ParseJob with its default limits, then Runner.Run) exactly the steps the gateway now builds for each of the seven checkers, on a small project with one broken file per language. Checked for each: the runner accepts the step, runs it, the summary line names the checker, and the broken file is reported where the checker's program is on the runner's PATH (python, json, javascript, shell, c, cpp here; go is not on the runner's PATH in this container, so its answer must name the missing program). Also checked: an argument of 6019 bytes, the size before the fix, is refused by the runner, as seen on the PC.

## How it was run

run.sh (kept in projects/input with the two harness test files) copies a test into each module for the run and removes it afterwards: the gateway test writes the steps of buildDiagnostics to a JSON file; the sandbox test reads the file, parses each step as a run_job with DefaultLimits and runs it. No container is involved: this is the runner's Go code in a test process, not the sandbox image. Go 1.24.7, python3 3.13, cloud container.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (tests); exit code 0; duration 1.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

sh run.sh <folder with zz_export_steps_test.go and zz_run_steps_test.go>   (from the repository root)

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/run.sh`: test project as it was given to the test
- `projects/input/zz_export_steps_test.go`: test project as it was given to the test
- `projects/input/zz_run_steps_test.go`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_191136Z_toolkits_85c53d7`
