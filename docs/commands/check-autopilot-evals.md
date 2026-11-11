# `scripts/check_autopilot_evals.py` - check the Autopilot eval tasks

**Purpose.** A benchmark task is only useful when its tests fail as shipped and pass with a correct fix. This script checks that for every task of `deploy/autopilot_evals.py` that carries a reference `solution` ([file page](../files/autopilot-evals.md)). TEST TOOLING: it is not part of any running service.

**Synopsis.** `python3 scripts/check_autopilot_evals.py`

**Privileges.** An ordinary user. No root, no network, no Docker.

## What it does

For each task with a `solution`:

1. Writes the project to a new private temporary folder.
2. Runs `python -B -m unittest -q` there. The tests must fail.
3. Writes the solution files over the project and runs the tests again. They must pass.
4. Checks that the solution touches exactly the files the task lists in `change`.

Tasks without a `solution` (the first five) are listed as skipped.

## Options, environment, output

- Options: none. Environment variables read: none.
- Output: one line per task (`ok`, `FAIL` with the reason, or `skip`) and a summary line.
- Exit codes: `0` every checked task is sound, `1` a task is not sound, `2` the check could not run.

## Examples

```bash
# Basic: check all tasks.
python3 scripts/check_autopilot_evals.py

# Common: in a pull request that adds a task, run it and paste the output.
python3 scripts/check_autopilot_evals.py && echo "eval tasks are sound"

# Advanced: run it in a throw-away container when the fixtures were written by someone else.
docker run --rm --network none -v "$PWD":/src:ro -w /src python:3.12-slim python3 scripts/check_autopilot_evals.py
```

## Security

- The fixtures are executed on the machine that runs the script. They are fixed files of this repository; review a changed fixture before running it, or use the container example (`--network none`, read-only mount).
- No shell is used (argument list, CWE-78), the folder comes from `tempfile` (CWE-377), each test run is limited to 60 seconds (CWE-400), and file names in a fixture must be plain `name.py` names (CWE-22).

## Dependencies

Python 3 standard library only. No third-party package, so no CVE check applies.
