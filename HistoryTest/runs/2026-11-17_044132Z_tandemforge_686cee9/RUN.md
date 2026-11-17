# 2026-11-17_044132Z_tandemforge_686cee9 — Project copies end to end: mock gateway, embedded node, host runner (host-os)

- **Date (UTC) / duration:** 2026-11-17T04:41:32Z / 3.5 s
- **Requested by / task or thread:** TandemForge-interop-phase-5b
- **Commit / branch / PR:** 686cee9984602ed3077f4133e83a78c15f12e26b / claude/project-thread-c44h2m (test harness at d16876d246e560841d121762bc7196bdbed6797b)
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

ADR-028 phase 5b: the embedded P2P-AI node keeps a project copy from granted gateway files and sends its snapshot; the host runner verifies it and runs a job and a session on it in the Linux OS sandbox. Also: a file that does not match its signed digest, the total cap, drop, and a job on a missing copy.

## How it was run

copies_e2e_as_nobody.sh copies the venv, TandemForge and the P2P-AI node test helpers to a world-readable folder and runs tf_copies_e2e.py as the unprivileged user nobody (the runner refuses root). Both scripts are in artifacts/.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 3.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `686cee998460` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/copies_e2e_as_nobody.sh`: other evidence
- `artifacts/tf_copies_e2e.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_044132Z_tandemforge_686cee9`
