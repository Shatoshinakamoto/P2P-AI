# 2026-12-07_080857Z_codexbox-linux_47549fc — codex-linux backend end to end as a non-root user (release helper, Ubuntu bubblewrap 0.9.0 with the opt-in)

- **Date (UTC) / duration:** 2026-12-07T08:08:57Z / 0.4 s
- **Requested by / task or thread:** ADR-039 M11 thread
- **Commit / branch / PR:** 47549fcf66d45f84200d78107c964321bb46e98c (plus uncommitted changes) / claude/project-thread-bfm2wz
- **Area / components under test:** codexbox-linux (e2e test)
- **Machine:** cloud container

## What was tested and why

Release p2p-codexbox-linux in a root-owned folder; probe (9 required checks) as non-root user nbtest with --accept-unfixed-bwrap; probe without the opt-in must refuse; Go sandbox tests with the real helper (probe, refusal without opt-in, job confined: secret read, network, system write blocked, .git writable)

## How it was run

Ubuntu 24.04 cloud container, bubblewrap 0.9.0-1ubuntu0.3 (older than 0.12.0, so the opt-in is used; Ubuntu lists 24.04 as vulnerable to CVE-2026-87766 at the time of the run). Helper copied to /opt/cbx (root-owned). Go test binary built from P2P-AI-Nodes/Go/internal/sandbox.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (tests); exit code 0; duration 0.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `47549fcf66d4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_080857Z_codexbox-linux_47549fc`
