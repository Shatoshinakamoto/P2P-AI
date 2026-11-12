# 2026-11-12_000014Z_web-fetch_f4ebe73 — Images of the web profile built from an empty cache (gateway, dev image, Go node, web runner, egress proxy)

- **Date (UTC) / duration:** 2026-11-12T00:00:14Z / 76.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** f4ebe736da875df98a68c05a876f972831bad84d / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (build test)
- **Machine:** cloud container

## What was tested and why

The five images the real-stack web fetch check uses, built from commit f4ebe73 with no cache, so the next two runs test this commit's code. The gateway image and the Python dev image use test-only variants of their Dockerfiles that give the cloud's TLS-intercepting authority to the module and pip download step only (BuildKit secret, in no image layer); the other three are the repository's Dockerfiles unchanged.

## How it was run

projects/input/build-images.sh from the repository root (docker build --no-cache --secret id=ca,...). Docker 29 in the cloud container.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 76.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f4ebe736da87` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/Dockerfile.gateway.cloudca`: test project as it was given to the test
- `projects/input/Dockerfile.node.cloudca`: test project as it was given to the test
- `projects/input/build-images.sh`: test project as it was given to the test
- `projects/input/cloud-ca.override.yml`: test project as it was given to the test
- `projects/input/web-e2e.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_000014Z_web-fetch_f4ebe73`
