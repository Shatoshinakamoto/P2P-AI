# 2026-11-17_063801Z_desktop_31077f5 — Live: mission and experimental controls against a real Go gateway (admin port step 4)

- **Date (UTC) / duration:** 2026-11-17T06:38:01Z / 2.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 31077f57a27724d78153973b4c06e71069a2ec64 / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (integration test)
- **Machine:** cloud container

## What was tested and why

core/tests/experimental_live.rs against a real Go gateway over TLS with Auto Improve and idle evaluations on. A user key starts an Auto Improve mission (the admin key cannot, by design); the admin key then pauses it, is refused a second pause, resumes it, is told it has no dossier, switches every mission off (it stops), is refused stopping the ended mission, switches missions on (nothing restarts), and pauses and resumes idle evaluations, each read back from the gateway.

## How it was run

live.sh builds the gateway at this commit, makes a throwaway CA and certificate, starts the gateway on 127.0.0.1, sets up the user key, project and mission with curl, then runs the ignored live test.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 2.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash live.sh REPO EMPTY_WORKDIR (live.sh is in projects/input)

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/live.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_063801Z_desktop_31077f5`
