# 2026-11-12_211614Z_peer-node-relay-docs_ce34ff2 — Docs checks after the peer node gateway relay docs

- **Date (UTC) / duration:** 2026-11-12T21:16:14Z / 0.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ce34ff25beb9d9187c80f506f4ee3a8b034bc257 / claude/project-thread-zbymsc
- **Area / components under test:** peer-node-relay-docs (other test)
- **Machine:** cloud container

## What was tested and why

The peer node relay change updated thirteen docs pages, the changelog and the security log. The generated DOCUMENTATION.md must match the pages, the API docs check must still find every route, and the docs bundle builder's own tests must pass.

## How it was run

python3 -I scripts/build_docs_bundle.py --check; python3 -I scripts/check_api_docs.py; python3 -I scripts/test_build_docs_bundle.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 11, failed 0, skipped 0 (tests); exit code 0; duration 0.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ce34ff25beb9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_211614Z_peer-node-relay-docs_ce34ff2`
