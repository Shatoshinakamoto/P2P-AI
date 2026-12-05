# 2026-12-02_010831Z_volunteer_f0550e1 — Volunteer setup --also-join, entrypoint upstream settings, options list (ADR-039 M1c)

- **Date (UTC) / duration:** 2026-12-02T01:08:31Z / 20.4 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** f0550e1bd165dc3a70579fc4826c9e3be77cb503 / M1c (branch claude/project-thread-b9erpn)
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

setup.sh --also-join with stub engine (file join, CA, auto pick, 14 refusals, token never printed), node entrypoint P2P_NODE_UPSTREAMS_FILE/MODE/HELP (Go only, refusals), regressions in the join, roles and gateway-sandbox setup tests, options.json check and rendered page

## How it was run

python3 -I on each test script; volunteer_options.py check and render --check; setup_bundle.py check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 91, failed 0, skipped 0 (tests); exit code 0; duration 20.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_volunteer_upstreams.py; python3 -I scripts/test_node_entrypoint.py; python3 -I scripts/test_volunteer_join.py; python3 -I scripts/test_volunteer_roles.py; python3 -I scripts/test_volunteer_gateway_sandbox.py; python3 -I scripts/volunteer_options.py check; python3 -I scripts/volunteer_options.py render --check; python3 -I scripts/setup_bundle.py check

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_010831Z_volunteer_f0550e1`
