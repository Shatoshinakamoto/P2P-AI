# 2026-11-17_124343Z_desktop_2c13468 — Security page live: real isolation probes and egress log from a PC stack, parsed by core security.rs

- **Date (UTC) / duration:** 2026-11-17T12:43:43Z / 15.7 s
- **Requested by / task or thread:** desktop admin port thread: Security tab
- **Commit / branch / PR:** 2c1346882e5d8a6f47609cd1759e6818c8e72eab / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Proves the Security page's two data sources on a real stack: a volunteer setup from main 9891896a on the Windows PC (role both, web tools in docs mode, website, llama3.2:1b). The three isolation probes setup chose were run with exactly the app's arguments (--profile probe run --rm -T --no-deps), three requests were sent through the egress proxy (a docs site, a private IP, a non-docs host), and the egress log was read with the app's command. The captured output is parsed here by core security.rs (tests/security_live.rs).

## How it was run

PC: dk22.cmd runs dk22.sh in Git Bash (setup, probes, busybox wget through egress:3128 on the web_internal network, compose logs). Cloud: P2P_LIVE_SECURITY_DIR=projects/input/captured cargo test --test security_live -- --ignored --nocapture. The stack was taken down with dk22-down.cmd afterwards.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 15.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Run dk22.cmd on a Windows PC with Docker Desktop and Git for Windows, copy D:\p2p-ai-ci\logs\dk22 and write probe-<name>.exit files with each probe's exit code from dk22.txt, then the cargo command above.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/captured/egress.out`: test project as it was given to the test
- `projects/input/captured/probe-backend.err`: test project as it was given to the test
- `projects/input/captured/probe-backend.exit`: test project as it was given to the test
- `projects/input/captured/probe-backend.out`: test project as it was given to the test
- `projects/input/captured/probe-gateway.exit`: test project as it was given to the test
- `projects/input/captured/probe-gateway.out`: test project as it was given to the test
- `projects/input/captured/probe-web.err`: test project as it was given to the test
- `projects/input/captured/probe-web.exit`: test project as it was given to the test
- `projects/input/captured/probe-web.out`: test project as it was given to the test
- `projects/input/dk22-down.cmd`: test project as it was given to the test
- `projects/input/dk22-pc-log.txt`: test project as it was given to the test
- `projects/input/dk22.cmd`: test project as it was given to the test
- `projects/input/dk22.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124343Z_desktop_2c13468`
