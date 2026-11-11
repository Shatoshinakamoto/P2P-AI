# 2026-11-11_144844Z_gateway_ca68b30 — Go gateway: full test suite with experience sharing through a federation hub (ADR-023 slice S3)

- **Date (UTC) / duration:** 2026-11-11T14:48:44Z / 107.2 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** ca68b30b58bb64ac1964d1cb6244221f189b4a97 / claude/project-thread-wray30
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Go gateway test suite with the race detector, on the commit that adds sharing of experience records between gateways through a federation hub (member call /v1/member/experience, hub relay, signed fed_experience command, separate foreign store, three opt-in settings). Shows the new tests pass together with every existing gateway, federation and experience-store test.

## How it was run

go test ./... -race -count=1 in P2P-AI-Gateways/Go on a cloud Linux container. Hubs and members are real gateway instances in one process talking over loopback TLS (httptest); nodes are the package's fakes. No Docker, no real model.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 107.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ca68b30b58bb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_144844Z_gateway_ca68b30`
