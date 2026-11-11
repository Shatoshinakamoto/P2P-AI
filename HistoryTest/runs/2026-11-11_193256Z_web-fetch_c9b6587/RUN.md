# 2026-11-11_193256Z_web-fetch_c9b6587 — Web runner check in real Docker, mode docs, images built with the Go 1.27.4 pin

- **Date (UTC) / duration:** 2026-11-11T19:32:56Z / 9.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** c9b658786c05c20f0592bab1f0a68f801ba1ee0d / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (e2e test)
- **Machine:** cloud container

## What was tested and why

The web runner, its probe and the egress proxy rebuilt from the checkout with the new pinned golang image, then the 26 checks of web-check over the runner's socket.

## How it was run

docker compose with deploy/compose.egress.yml, profile web, mode docs. TEST ONLY override projects/input/cloud-ca.override.yml: the runner trusts the authority with which this cloud container re-terminates outbound TLS; certificate verification stays on.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 9.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

docker compose -f deploy/compose.egress.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check egress web web-check; docker compose -f deploy/compose.egress.yml --profile web down -v (in the cloud container add -f projects/input/cloud-ca.override.yml)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud-ca.override.yml`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_193256Z_web-fetch_c9b6587`
