# 2026-11-17_005733Z_tandemforge_908285c — Host runner tests as an ordinary user: OS sandbox escape tests (ADR-0006 phase 4)

- **Date (UTC) / duration:** 2026-11-17T00:57:33Z / 19.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 908285c / not recorded
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

tests/test_hostrun_policy.py and tests/test_hostrun_runner.py at 908285c run as the unprivileged nobody user (uid 65534), so the self-test and the host-os escape tests run: no read of ~/.ssh, no listing of home, no write outside the job folder or into the runner folder, no shell, no exec of a file the job wrote, no TCP to loopback or the internet, no Unix socket, no signal to the runner, no new namespace, read-only scope readable but not writable, a process left behind in its own session is killed; process and memory limits; both with and without namespaces (Landlock and seccomp alone).

## How it was run

run_as_nobody.sh copies packages/python and the test venv to /tmp/tfn (world readable) and runs pytest there under setpriv as uid 65534 with a clean environment

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 19.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `908285c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run_as_nobody.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_005733Z_tandemforge_908285c`
