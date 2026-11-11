# 2026-11-11_234759Z_web-fetch_ea8a0c2 — Web fetch, gateway side: the new tests by name

- **Date (UTC) / duration:** 2026-11-11T23:47:59Z / 22.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ea8a0c2b5492a2fe4e2f52b30299aad38cd183a2 / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (unit test)
- **Machine:** cloud container

## What was tested and why

The gateway half of web_fetch: URL shape rules, net capability records, the GATEWAY_NET_* settings, deny by default (also MCP sessions and chat completions), the tool route with a fake node (routing, trust levels, confined runner only, hostile node answers, size caps, page errors), the approval of new hosts in agent runs, and the stop of Autopilot auto-approve after web content; plus the registry, table and example tests the change touches.

## How it was run

go test -v -count=1 -race with a -run filter in P2P-AI-Gateways/Go (Go 1.26.0 local toolchain; module go directive).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (tests); exit code 0; duration 22.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ea8a0c2b5492` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_234759Z_web-fetch_ea8a0c2`
