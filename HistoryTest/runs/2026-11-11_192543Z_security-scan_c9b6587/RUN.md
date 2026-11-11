# 2026-11-11_192543Z_security-scan_c9b6587 — Go version inside the old and the new pinned golang images

- **Date (UTC) / duration:** 2026-11-11T19:25:43Z / 1.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** c9b658786c05c20f0592bab1f0a68f801ba1ee0d / claude/project-thread-zbymsc
- **Area / components under test:** security-scan (scan test)
- **Machine:** cloud container

## What was tested and why

Shows by running the images what the pins hold: the alpine pin used until now (digest fa3d5968...) and the two pins after this change (alpine 0a5f7fe7..., bookworm 4fa7c968... whose digest did not change, only its tag text). The check fails unless the old pin prints go1.27.3 and both new pins print go1.27.4.

## How it was run

docker run --rm of each image by digest with the command go version; Docker 29 in the cloud container; images pulled from Docker Hub by digest.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

docker run --rm golang@sha256:<digest> go version, for the three digests in command.txt

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192543Z_security-scan_c9b6587`
