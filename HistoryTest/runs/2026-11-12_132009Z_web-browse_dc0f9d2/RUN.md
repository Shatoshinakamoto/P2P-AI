# 2026-11-12_132009Z_web-browse_dc0f9d2 — web_browse: Go node module tests, p2pweb settings, setup --browser, compose and pins

- **Date (UTC) / duration:** 2026-11-12T13:20:09Z / 93.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** dc0f9d2775758b9619469a403ae2cca1ab75232f / claude/project-thread-zbymsc
- **Area / components under test:** web-browse (unit test)
- **Machine:** cloud container

## What was tested and why

The web runner's browser slice: browse.go against a fake Playwright MCP (allow-listed tools in order, step grammar, leaving the site, proxy refusals, timeouts, message bounds, minimal child environment), the browse route (signature, command type, replay, busy), the node forwarding web_browse only to a runner with a browser, p2pweb's P2P_WEB_BROWSER settings, setup.sh --browser, the compose overlays and the Dockerfile pins.

## How it was run

run_browser_unit.sh: go vet (linux and windows), go test ./... -race, govulncheck on P2P-AI-Nodes/Go with Go 1.27.4; p2pweb --check as an unprivileged user; setup.sh --no-start in a throwaway copy; docker compose config; check-dockerfile-pins.py.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 6 (packages); exit code 0; duration 93.9 s.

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
- `projects/input/run_browser_unit.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_132009Z_web-browse_dc0f9d2`
