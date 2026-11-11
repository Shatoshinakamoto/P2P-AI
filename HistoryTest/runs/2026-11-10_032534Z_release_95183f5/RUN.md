# 2026-11-10_032534Z_release_95183f5 — PC batch pass 3: Windows Go tests, govulncheck, sandbox smoke, docker-p2p, negative, web builds

- **Date (UTC) / duration:** 2026-11-10T03:25:34Z / 12360.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 95183f532e938fdec7c3f3648d67e19065c25ffa / not recorded
- **Area / components under test:** release (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Third batched pass: unit tests, Go gateway and node tests on Windows, govulncheck for gateway and node, sandbox smoke, docker-p2p (Go), docker-negative, web and decentralized web builds.

## How it was run

Windows PC, Docker Desktop, host Go 1.27.0 at the time. docker-negative ran later from run-batch3b.cmd.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:21:06Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Unit 22 OK. Go gateway tests ok. Sandbox smoke 59/59. docker-negative pass. Web build and decentralized web build ok.

passed not counted, failed not counted, skipped not counted; duration 12360.0 s.

## Failures and analysis

Go node tests: build failed on Windows (fixed in #209). govulncheck: 11 (gateway) and 10 (node) standard-library findings because the host Go 1.27.0 was older than the pinned 1.27.3 (environment, fixed by updating host Go; re-check clean in the tk run). docker-p2p stalled on a model pull and was stopped with Ctrl+C (harness/network, no product verdict).

## Verdict: partial

Several parts passed; node build and govulncheck failed for known causes, docker-p2p did not finish.

## How to reproduce

Check out commit `95183f532e93` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/b3/b3-clone.log`: log of the run
- `logs/b3/b3-dec.log`: log of the run
- `logs/b3/b3-done.txt`: log of the run
- `logs/b3/b3-env.log`: log of the run
- `logs/b3/b3-govuln-gw.log`: log of the run
- `logs/b3/b3-govuln-install.log`: log of the run
- `logs/b3/b3-govuln-node.log`: log of the run
- `logs/b3/b3-gw-go.log`: log of the run
- `logs/b3/b3-hash.txt`: log of the run
- `logs/b3/b3-neg-go.json`: log of the run
- `logs/b3/b3-neg-go.log`: log of the run
- `logs/b3/b3-node-go.log`: log of the run
- `logs/b3/b3-p2p-go.log`: log of the run
- `logs/b3/b3-sbx.log`: log of the run
- `logs/b3/b3-sha.txt`: log of the run
- `logs/b3/b3-toolkit.log`: log of the run
- `logs/b3/b3-ts-gw.log`: log of the run
- `logs/b3/b3-unit.log`: log of the run
- `logs/b3/b3-web.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_032534Z_release_95183f5`
