# 2026-12-05_120648Z_node-go_1b65b52 — PR 656 merged with main: Go node module, volunteer setup and entrypoint tests

- **Date (UTC) / duration:** 2026-12-05T12:06:48Z / 115.2 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 1b65b523e129986993a1b904c734835ff2f3fa79 / PR 656 after merging main
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The M1c branch after merging 36 main commits (licence gate, NEXUS parity): whole Go node module, setup --also-join, entrypoint, join/roles/gateway-sandbox setup tests, options and bundle lists

## How it was run

go vet + go test -race ./... in P2P-AI-Nodes/Go; python3 -I test scripts; volunteer_options check; setup_bundle check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 91, failed 0, skipped 0 (tests); exit code 0; duration 115.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go vet ./... && go test -race -count=1 ./... && cd ../.. && for t in test_volunteer_upstreams test_node_entrypoint test_volunteer_join test_volunteer_roles test_volunteer_gateway_sandbox; do python3 -I scripts/$t.py; done

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_120648Z_node-go_1b65b52`
