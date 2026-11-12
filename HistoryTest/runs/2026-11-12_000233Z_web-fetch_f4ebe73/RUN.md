# 2026-11-12_000233Z_web-fetch_f4ebe73 — Real stack, proxy mode open: web_fetch through the whole chain, a public name that resolves to a private address

- **Date (UTC) / duration:** 2026-11-12T00:02:33Z / 25.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** f4ebe736da875df98a68c05a876f972831bad84d / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (e2e test)
- **Machine:** cloud container

## What was tested and why

The same chain as the docs-mode run with P2P_EGRESS_MODE=open: every public host is allowed, so the check that matters is that https://192.168.1.1.nip.io/ (a public name that resolves to a private address) is refused by the proxy after it resolved the name, and comes back as a page error; plus the same switch, page, refusal and log checks.

## How it was run

projects/input/web-e2e.sh open (sets SMOKE_WEB_PRIVATE_URL=https://192.168.1.1.nip.io/). Same images, throw-away env file and test-only CA override as the docs-mode run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 25.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f4ebe736da87` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_000233Z_web-fetch_f4ebe73`
