# 2026-11-12_095316Z_docs_821469d — Removal of p2p-ai-model-network: moved parts still work

- **Date (UTC) / duration:** 2026-11-12T09:53:16Z / 22.8 s
- **Requested by / task or thread:** Clean up project docs and layout
- **Commit / branch / PR:** 821469db690a7b9bc711d7f6fc0373e267c97e8e / claude/project-thread-rlz1bm
- **Area / components under test:** docs (integration test)
- **Machine:** cloud container

## What was tested and why

After the approved removal of p2p-ai-model-network and four stale root files: control.proto builds and lints at protocol/control and has no breaking change against main's copy at the old path; scripts/peer-agent.mjs refuses missing arguments and plain HTTP to a remote host, sends one heartbeat with a bearer token and the expected fields to a local receiver, and never prints the token; the old folder and files are gone; every remaining mention of an old path is a dated note or protected web source.

## How it was run

bash moved_parts_check.sh <repo> 88cca90 on the cloud container (script and receiver are in artifacts/). Loopback only, a throw-away test token, Node.js and the pinned buf 1.74.0 from protocol/control/package-lock.json.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 22.8 s.

## Failures and analysis

None. Known follow-up, not a failure: the web app's Join page still prints node cli/peer-agent.mjs, and src/lib/db.ts names the old schema path; both are web project source and were not changed.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

git checkout <commit>; bash artifacts/moved_parts_check.sh "$PWD" 88cca906e20bc78c312325f0794ef91850118547

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/heartbeat_receiver.py`: other evidence
- `artifacts/moved_parts_check.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_095316Z_docs_821469d`
