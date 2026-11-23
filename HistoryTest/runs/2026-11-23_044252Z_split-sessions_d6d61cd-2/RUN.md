# 2026-11-23_044252Z_split-sessions_d6d61cd-2 — Go unit tests: p2pshard (16) and gateway pipelines (6), plus the full gateway suite

- **Date (UTC) / duration:** 2026-11-23T04:42:52Z / not recorded
- **Requested by / task or thread:** split-sessions-S5
- **Commit / branch / PR:** d6d61cd2 / claude/project-thread-6ls8ie
- **Area / components under test:** split-sessions (unit test)
- **Machine:** cloud container

## What was tested and why

p2pshard: config validation, secret permissions, gateway signature, time window and replay (incl. upper-case nonce), malicious bodies, busy 429, failure detail hidden, fake head runner (success, refusal, deadline, output flood, cleanup), registration and redirect refusal. Gateway: pipelines file parsing (17 bad cases), plan key requirement, fresh verified plans per request only to the head, head offline fails closed, bad file stops the start, admin config schema. Then the whole gateway module suite.

## How it was run

go test -count=1 -v ./internal/shard/ ./cmd/p2pshard/ (P2P-AI-Nodes/Go); go test -count=1 -v -run 'Pipeline|TestConfigSchema' ./internal/gateway/ and go test -count=1 ./... (P2P-AI-Gateways/Go); GOOS=windows go vet of the p2pshard packages. Go 1.27, Linux x86_64.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

p2pshard 16 PASS 0 FAIL; gateway pipeline and schema tests 6 PASS; full gateway suite exit 0; Windows vet clean.

passed 22, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run the commands in each Go module.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gateway-go.log`: log of the run
- `logs/gateway-pipeline-v.log`: log of the run
- `logs/go-shard-windows-vet.log`: log of the run
- `logs/go-shard.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_044252Z_split-sessions_d6d61cd-2`
