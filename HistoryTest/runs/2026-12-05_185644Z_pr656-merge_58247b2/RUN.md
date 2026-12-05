# 2026-12-05_185644Z_pr656-merge_58247b2 — PR 656 after merging main 98f2c75b: Go node vet+tests, script tests, config parse

- **Date (UTC) / duration:** 2026-12-05T18:56:44Z / 78.3 s
- **Requested by / task or thread:** Merge ready open pull requests
- **Commit / branch / PR:** 58247b29cd0497039cfd7d3b323eedf52320c09a / PR 656
- **Area / components under test:** pr656-merge (integration test)
- **Machine:** cloud container

## What was tested and why

PR 656 (volunteer node serves more gateways from join files, ADR-039 M1c) updated with current main (conflicts only in HistoryTest index and CHANGELOG), checked before merging.

## How it was run

go vet + go test -count=1 ./... in P2P-AI-Nodes/Go; pytest scripts/test_local_ci.py and test_node_entrypoint.py; unittest runner for scripts/test_volunteer_upstreams.py; bash -n on the entrypoint and volunteer setup; parse options.json and compose.upstreams.yml. Not run here: Tauri cargo clippy, web lint and the full PC local-ci.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (tests); exit code 0; duration 78.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

git merge origin/main into PR 656 head; bash verify_656.sh

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/verify_656.sh`: test project as it was given to the test
- `projects/input/verify_deps.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_185644Z_pr656-merge_58247b2`
