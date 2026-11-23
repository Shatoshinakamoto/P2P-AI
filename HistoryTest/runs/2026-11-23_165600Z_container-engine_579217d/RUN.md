# 2026-11-23_165600Z_container-engine_579217d — volunteer_stack_e2e.sh on the PC's Hyper-V podman machine with the Windows-podman mode test (run 3)

- **Date (UTC) / duration:** 2026-11-23T16:56:00Z / not recorded
- **Requested by / task or thread:** Use Docker or Podman instead of WSL thread
- **Commit / branch / PR:** 579217d9 / claude/project-thread-0fo2r5
- **Area / components under test:** container-engine (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of run 2 (2026-11-23_163343Z_container-engine_6e67f74) after the tls/ mode test was changed for Windows podman machines: it checks that UID 10001 reads tls/server/tls.key and tls.crt and prints SKIP for the CA-key half, because the share shows every file as 0666.

## How it was run

Same as run 2: P2P_CONTAINER_ENGINE=podman CONTAINER_CONNECTION=p2p-hyperv bash scripts/volunteer_stack_e2e.sh --replace --no-canary in a fresh clone of the branch under the user folder; machine started and stopped through the scheduled tasks.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: pass, e2e rc 0. 29 PASS, 0 FAIL, 4 SKIP (secrets/ mode on NTFS, CA-key half of the mode test, host canary by option). Setup rc 0, three probes isolated, internal bridges without host address, node advertises mock-model:1b, chat 17 ms on attempt 1, code job as the sandbox user, no network from jobs, teardown leaves nothing.

passed 29, failed 0, skipped 4.

## Failures and analysis

none

## Verdict: pass

every check passed; skips are by design and explained in the log

## How to reproduce

As run 2, at commit 579217d9 or later.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/hv-e2e-run3.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_165600Z_container-engine_579217d`
