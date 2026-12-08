# 2026-12-08_042621Z_licence_64d7fc1 — ADR-056 licence mirrors, facts generator, --commercial-only

- **Date (UTC) / duration:** 2026-12-08T04:26:21Z / 25.4 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 64d7fc1011b7dfb0d46fc594df8e6d3e5cbc96e6 / claude/project-thread-s9djwn
- **Area / components under test:** licence (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/license_policy.py facts (deploy/model-licenses.json drift test), ollama_models.py --commercial-only, licence_mirror_sync_check.py (26 ids, fingerprints, nexus-engine sibling on its branch), CLI Go, desktop node --test + tsc, web vitest + tsc

## How it was run

one script running each suite in turn

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 37, failed 0, skipped 0 (tests); exit code 0; duration 25.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash /tmp/adr056_mirrors.sh from the repo root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_042621Z_licence_64d7fc1`
