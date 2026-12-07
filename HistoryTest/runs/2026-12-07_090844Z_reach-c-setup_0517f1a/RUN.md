# 2026-12-07_090844Z_reach-c-setup_0517f1a — Rendezvous-only gateways: setup.sh, p2pnode pick, desktop core and UI smoke

- **Date (UTC) / duration:** 2026-12-07T09:08:44Z / 157.2 s
- **Requested by / task or thread:** W5 network reach thread, type C setup follow-up
- **Commit / branch / PR:** 0517f1a71a00fe71730d5fd9bf896c9f47a18bc7 / claude/project-thread-1k8n99
- **Area / components under test:** reach-c-setup (integration test)
- **Machine:** cloud container

## What was tested and why

Volunteer setup and desktop app support for rendezvous-only (punch-only) gateways: setup.sh gateway and node options and refusals with stub engines, --join auto pick lines, options.json checks, Go node package, desktop core tests and clippy, desktop UI smoke against a fresh build.

## How it was run

bash /tmp/rn/run-c-setup.sh from the repository root (script text in NOTES.md).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 68, failed 0, skipped 0 (tests); exit code 0; duration 157.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Run the same commands: python3 -I scripts/test_volunteer_{reach,join,upstreams,dev_orchestrator,options}.py; volunteer_options.py check/render --check; go test ./internal/node/; cargo test + clippy in P2P-AI-Desktop/core; npm run build && npm run ui-smoke in P2P-AI-Desktop/app.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_090844Z_reach-c-setup_0517f1a`
