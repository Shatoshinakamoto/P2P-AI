#!/usr/bin/env python3
"""scripts/check_autopilot_evals.py -- checks the Autopilot eval tasks themselves (TEST TOOLING).

Purpose: a benchmark task is only useful when its tests fail as shipped and pass with a correct fix. For every task of
deploy/autopilot_evals.py that carries a reference "solution", this script writes the project to a fresh temporary
folder, runs its unit tests (they must fail), applies the solution (they must pass) and checks that the solution only
touches the files the task names in "change". Run it after adding or editing a task.

Inputs / trust boundary: only the fixed fixtures of this repository. They are executed here, on the developer's
machine, with the current Python; run it in a container or CI job when the fixtures were changed by someone else.
Security: no network, no shell (argument list, CWE-78), a private temporary directory (tempfile, CWE-377), a time
limit per test run (CWE-400), file names from the fixtures are checked to be plain names (CWE-22).
Dependencies: standard library only.

Usage: python3 scripts/check_autopilot_evals.py          (exit 0 = every task with a solution is sound)
Exit codes: 0 sound, 1 a task is not sound, 2 could not run.
"""
import os
import re
import subprocess
import sys
import tempfile

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "deploy"))
from autopilot_evals import EVALS, TIERS  # noqa: E402

NAME = re.compile(r"^[a-z_][a-z0-9_]*\.py$")  # SECURITY: plain file names only, no path parts (CWE-22)


def run_tests(folder):
    """Run the project's unit tests in folder. Returns True when they all pass."""
    # SECURITY: fixed argument list, no shell; -I-like isolation is not used because the tests import their own folder.
    p = subprocess.run([sys.executable, "-B", "-m", "unittest", "-q"], cwd=folder, capture_output=True, timeout=60)
    return p.returncode == 0


def write(folder, files):
    for name, content in files.items():
        if not NAME.match(name):
            raise SystemExit("bad file name in a fixture: " + repr(name[:40]))
        with open(os.path.join(folder, name), "wb") as f:
            f.write(content)


def main():
    bad, checked = 0, 0
    for task, t in sorted(EVALS.items()):
        sol = t.get("solution")
        if not sol:
            print(f"skip  {task} (no reference solution)")
            continue
        checked += 1
        problems = []
        if sorted(sol) != sorted(t["change"]):
            problems.append("solution files differ from 'change'")
        with tempfile.TemporaryDirectory() as d:
            write(d, t["files"])
            if run_tests(d):
                problems.append("tests pass as shipped")
            write(d, sol)
            if not run_tests(d):
                problems.append("tests fail with the reference solution")
        if problems:
            bad += 1
            print(f"FAIL  {task}: " + "; ".join(problems))
        else:
            print(f"ok    {task}")
    # Every eval tier must name known tasks, each once (a typo would silently shorten a batch).
    for tier, tasks in sorted(TIERS.items()):
        if not tasks or len(set(tasks)) != len(tasks) or any(x not in EVALS for x in tasks):
            bad += 1
            print(f"FAIL  tier {tier}: unknown, repeated or no tasks")
        else:
            print(f"ok    tier {tier}: {' '.join(tasks)}")
    print(f"{checked} task(s) checked, {bad} not sound")
    return 1 if bad else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, subprocess.TimeoutExpired) as e:
        print("could not run:", type(e).__name__)
        sys.exit(2)
