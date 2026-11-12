# 2026-11-12_122309Z_node-pickup_23f6fb6 — Go gateway and Go node suites after merging main (model worker) into the instant-pickup branch

- **Date (UTC) / duration:** 2026-11-12T12:23:09Z / 151.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 23f6fb60c46fdc6e1a49e92d11356c482020dc40 / PR #385
- **Area / components under test:** node-pickup (unit test)
- **Machine:** cloud container

## What was tested and why

PR #385 (instant pickup, departed nodes) was merged with main, which brought the Go node's background model worker (#386). Both change the Go node's heartbeat loop, so the whole Go gateway and Go node modules are re-run on the merge commit before #385 merges.

## How it was run

projects/input/run_go_suites.sh: Go 1.27.4; go vet for Linux and Windows; go test ./... -race -count=1 for the gateway and the Go node; govulncheck on both.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 7 (packages); exit code 0; duration 151.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `23f6fb60c46f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `projects/input/run_go_suites.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_122309Z_node-pickup_23f6fb6`
