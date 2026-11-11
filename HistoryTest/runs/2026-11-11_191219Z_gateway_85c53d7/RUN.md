# 2026-11-11_191219Z_gateway_85c53d7 — compose_check: the sanitizer and route tests by name

- **Date (UTC) / duration:** 2026-11-11T19:12:19Z / 2.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 85c53d7cd06125ed76a81f34355802ebb442fd94 / claude/project-thread-zbymsc
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The tests of the compose safeguard checker (compose_policy.go, compose_tools.go; toolkit compose-lab), recorded because the feature page had no archived run of its own: host mounts, the Docker socket, privileged mode, host namespaces, devices, capabilities, published ports and LAN networks are removed or refused while the rest of the file is kept; a safe file passes unchanged; files that cannot be made safe are refused; the YAML reader's limits; the tool route.

## How it was run

go test ./internal/gateway -race -count=1 -v -run 'TestSanitizeCompose|TestParseComposeText|TestEscapeDollar|TestComposeCheckRoute' in P2P-AI-Gateways/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 2.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test ./internal/gateway -race -count=1 -v -run 'TestSanitizeCompose|TestParseComposeText|TestEscapeDollar|TestComposeCheckRoute'

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_191219Z_gateway_85c53d7`
