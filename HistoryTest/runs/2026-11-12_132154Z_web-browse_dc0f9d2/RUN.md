# 2026-11-12_132154Z_web-browse_dc0f9d2 — web_browse end to end: the browser image behind the egress proxy (cloud Docker)

- **Date (UTC) / duration:** 2026-11-12T13:21:54Z / 42.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** dc0f9d2775758b9619469a403ae2cca1ab75232f / claude/project-thread-zbymsc
- **Area / components under test:** web-browse (e2e test)
- **Machine:** cloud container

## What was tested and why

The browser image (deploy/Dockerfile.web --target browser) in the isolated egress test stack: the runner on an internal network only, Playwright MCP opening a real public page through the egress proxy as an accessibility snapshot with element references, a click step, an https page whose certificate Chromium must not trust, mode docs refusing an unlisted host for the browser, and every refusal of the probe (steps outside the grammar, private and file addresses, wrong command types, replays, the probe's own lack of network).

## How it was run

run_browser_e2e.sh: build the browser image from a scratch copy of deploy/Dockerfile.web whose npm line reads the cloud's intercepting CA from a BuildKit secret (one changed line, shown by diff), build the probe image unchanged, then docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml -f cloud-ca.override.yml up in mode open (http://example.com/ for the browser) and in mode docs. The CA override is test-only and applies to the Go fetcher only; Chromium keeps refusing the cloud's certificates.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 77, failed 0, skipped 0 (packages); exit code 0; duration 42.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `dc0f9d277575` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/Dockerfile.web.cloud`: test project as it was given to the test
- `projects/input/cloud-ca.override.yml`: test project as it was given to the test
- `projects/input/run_browser_e2e.sh`: test project as it was given to the test
- `results/be2e_out/round-docs.log`: result file
- `results/be2e_out/round-open.log`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_132154Z_web-browse_dc0f9d2`
