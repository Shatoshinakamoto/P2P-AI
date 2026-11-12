# 2026-11-12_132328Z_web-browse_bbbf8ef — web_browse end to end with the default block list for Chromium's own calls

- **Date (UTC) / duration:** 2026-11-12T13:23:28Z / 27.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** bbbf8efdeabf1e1e47694588346f8d8a1eb12f5e / claude/project-thread-zbymsc
- **Area / components under test:** web-browse (e2e test)
- **Machine:** cloud container

## What was tested and why

The same end-to-end check as 2026-11-12_132154Z_web-browse_dc0f9d2 after the browser overlays got a default P2P_EGRESS_BLOCK_HOSTS: Chromium's own calls to Google (sign-in, component updates, connectivity checks) must now be refused by the proxy in mode open, and every probe check must still pass.

## How it was run

run_browser_e2e.sh as before (scratch Dockerfile copy with the CA secret on the npm line, compose.egress.yml + compose.egress.browser.yml + the test-only CA override for the Go fetcher), modes open and docs; the proxy log is summarised as host and outcome counts.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 77, failed 0, skipped 0 (packages); exit code 0; duration 27.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bbbf8efdeabf` and run the commands in `command.txt` in an environment like the one in `environment.md`.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_132328Z_web-browse_bbbf8ef`
