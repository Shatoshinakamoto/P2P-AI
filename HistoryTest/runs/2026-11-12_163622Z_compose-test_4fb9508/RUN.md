# 2026-11-12_163622Z_compose-test_4fb9508 — volunteer_stack_e2e.sh --replace --docker-tests on Docker Desktop 29.9.2 (PC)

- **Date (UTC) / duration:** 2026-11-12T16:36:22Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 4fb9508 / not recorded
- **Area / components under test:** compose-test (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Volunteer stack with the compose broker: setup --docker-tests, then compose_up_test through the gateway HTTPS API on the PC's Docker Desktop (section 2 with --compose).

## How it was run

bash scripts/volunteer_stack_e2e.sh --replace --docker-tests in Git Bash, fresh image build, no other Docker run active.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd27-4fb9508` on 2026-11-12T16:36:22Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: pass, rc=0. Key lines PASS: the stack ran on this machine's Docker and passed (2858 ms); inside the stack: services reach each other by name, no internet, metadata, outside names, host files or capabilities; a failing test is a failing result with its exit code and log; an image from a registry the volunteer does not allow is refused by the broker; no container or network of the stack is left; no compose test container, network or volume is left. SKIPs as expected: secrets/ mode 700 (NTFS has no POSIX modes) and host canary (Docker Desktop). Probe target addresses in the log are the generic list from the repo, not this network.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

bash scripts/volunteer_stack_e2e.sh --replace --docker-tests (Git Bash, Docker Desktop, MSYS_NO_PATHCONV=1).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd27-composels-after.log`: log of the run
- `logs/rd27-composels-before.log`: log of the run
- `logs/rd27-e2e.log`: log of the run
- `logs/rd27-engine.log`: log of the run
- `logs/rd27-env.log`: log of the run
- `logs/rd27-leftover-containers.log`: log of the run
- `logs/rd27-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_163622Z_compose-test_4fb9508`
