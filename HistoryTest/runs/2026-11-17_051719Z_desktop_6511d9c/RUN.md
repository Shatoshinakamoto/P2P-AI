# 2026-11-17_051719Z_desktop_6511d9c — Desktop core federation controls against a live Go hub and member gateway (TLS)

- **Date (UTC) / duration:** 2026-11-17T05:17:19Z / 4.1 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 6511d9c4f14f3901d79aedc8a056e56c05d89746 / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (integration test)
- **Machine:** cloud container

## What was tested and why

Routes and bodies match the Go gateway; the join token file the app writes (0600, token only) is accepted by a real member gateway; refusals come back as plain messages: same cluster twice, existing token path, move to a missing cluster, delete a cluster with members, approve a revoked member, lists on a non-hub. Approve trusted, move to a cluster, leave from the member side (twice), revoke, delete the emptied cluster; revoking the member revoked its token.

## How it was run

projects/input/live.sh builds the gateway and federation-hub commands from this commit, makes a throwaway CA, starts the hub on 127.0.0.1:18443/18444, runs the test's setup phase, starts the member on 127.0.0.1:18445 with the token file, runs the manage phase, and prints the hub's audit lines and the member's federation log lines (member ids replaced).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 4.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

mkdir work && bash projects/input/live.sh <repo> work

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/live.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_051719Z_desktop_6511d9c`
