# 2026-11-12_000146Z_web-fetch_f4ebe73 — Real stack, proxy mode docs: web_fetch through gateway, Go node, web runner and egress proxy

- **Date (UTC) / duration:** 2026-11-12T00:01:46Z / 25.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** f4ebe736da875df98a68c05a876f972831bad84d / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (e2e test)
- **Machine:** cloud container

## What was tested and why

The whole chain of the main stack with the new profile web: the gateway signs web_fetch, the Go node forwards it to the web runner's socket, the runner fetches through the egress proxy. deploy/smoke_web.py checks the switch per key role (GATEWAY_NET_TOOLS=admin), availability, a public page as untrusted text, links, max_chars, refusals by the gateway (private and local addresses, bad arguments) and by the proxy (unlisted host in mode docs), and chat completions. Then the gateway log is searched for any fetched host name (there must be none).

## How it was run

projects/input/web-e2e.sh docs: docker compose up --wait with --profile web (images of run 2026-11-12_000014Z), run --rm web-e2e, logs check, down -v. A throw-away env file with random secrets outside the repository. Test-only override cloud-ca.override.yml makes the web runner trust the cloud's TLS-intercepting authority (verification stays on).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 25.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f4ebe736da87` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/Dockerfile.gateway.cloudca`: test project as it was given to the test
- `projects/input/Dockerfile.node.cloudca`: test project as it was given to the test
- `projects/input/build-images.sh`: test project as it was given to the test
- `projects/input/cloud-ca.override.yml`: test project as it was given to the test
- `projects/input/web-e2e.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_000146Z_web-fetch_f4ebe73`
