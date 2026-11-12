# 2026-11-12_153239Z_compose-test_2e2d86c — compose_up_test end to end: gateway, node, broker, Docker

- **Date (UTC) / duration:** 2026-11-12T15:32:39Z / 96.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2e2d86c1b7e7caf0bff8165a474ce294050b6e7e (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-test (integration test)
- **Machine:** cloud container

## What was tested and why

The all-in-one volunteer stack set up from nothing with setup.sh --docker-tests --dev-tools (own gateway, mock Ollama, Linux sandbox, web docs, compose broker), then compose_up_test called through the gateway's HTTPS API with an admin-role key: a careless compose file is made safe first (ports, privileged, host networking, host and socket mounts removed); the stack runs on the cloud's Docker and passes; from inside, services reach each other by name and nothing else (internet, metadata, outside names, host files, capabilities); a failing test comes back as a failing result with its exit code and log; an image from a registry the volunteer does not allow is refused by the broker; the teardown leaves no compose test object.

## How it was run

A scratch script (steps in NOTES.md): build gateway, node and broker images from git archive HEAD with vendored gateway modules, then scripts/volunteer_stack_e2e.sh --replace --no-build --docker-tests.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 96.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2e2d86c1b7e7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_153239Z_compose-test_2e2d86c`
