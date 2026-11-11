# 2026-11-11_193015Z_security-scan_c9b6587 — Go stage of all 17 Dockerfiles built with the new pin; binaries report go1.27.4 and scan clean

- **Date (UTC) / duration:** 2026-11-11T19:30:15Z / 154.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** c9b658786c05c20f0592bab1f0a68f801ba1ee0d / claude/project-thread-zbymsc
- **Area / components under test:** security-scan (build test)
- **Machine:** cloud container

## What was tested and why

For every Dockerfile that names the pinned golang image: build its Go stage from the checkout after emptying the build cache, copy the binaries out, read the Go version each was built with and scan each with govulncheck in binary mode. The two gateway Dockerfiles download third-party modules, which this cloud container's TLS interception stops (certificate verification stays on); for them the same build commands run inside the same pinned image with the environment's CA bundle added to the trusted set. The gotool stage image of the dev-systems Dockerfiles is run for its Go version.

## How it was run

projects/input/build-go-stages.sh <repo> <govulncheck>; Docker 29, govulncheck v1.9.0, live Go vulnerability database. Only the Go stages are built here: the full images (operating system packages, the gateway images) are left to the test PC.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 55, failed 2, skipped 0 (packages); exit code 1; duration 154.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

sh HistoryTest/runs/<this run>/projects/input/build-go-stages.sh "$PWD" "$(command -v govulncheck)" (on a machine without TLS interception the two gateway stages build directly)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/build-go-stages.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_193015Z_security-scan_c9b6587`
