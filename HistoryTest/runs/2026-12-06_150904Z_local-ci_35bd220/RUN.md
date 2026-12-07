# 2026-12-06_150904Z_local-ci_35bd220 — PC local-ci on PR 663: 4/4 checks pass

- **Date (UTC) / duration:** 2026-12-06T15:09:04Z / 3468.0 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** 35bd22064b98ede5bd1d60bdd3e0b359b91ff41d / 663
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

The PC's automatic checks (test-all, desktop, volunteer-setup-ps1, scripts) on the PR head.

## How it was run

scripts/local_ci.py scheduled task on the owner's PC; full run folder stays on the PC (2026-12-06_150904Z_Shatoshinakamoto__P2P-AI_35bd22064b98).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

4/4 pass: test-all 58m26s, desktop 10 steps, volunteer-setup-ps1, scripts. The previous head 8f6891fe failed only desktop step 9 (setup_bundle check, fixed in 6cde7994).

passed 4, failed 0, skipped not counted; duration 3468.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts\local_ci.py once --repo Shatoshinakamoto/P2P-AI --check test-all --sha 35bd22064b98ede5bd1d60bdd3e0b359b91ff41d --force

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/local-ci-663.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_150904Z_local-ci_35bd220`
