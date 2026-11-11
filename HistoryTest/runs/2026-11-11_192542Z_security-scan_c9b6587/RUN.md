# 2026-11-11_192542Z_security-scan_c9b6587 — Dockerfile pin rules and release script tests after the Go 1.27.4 pin

- **Date (UTC) / duration:** 2026-11-11T19:25:42Z / 0.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** c9b658786c05c20f0592bab1f0a68f801ba1ee0d / claude/project-thread-zbymsc
- **Area / components under test:** security-scan (scan test)
- **Machine:** cloud container

## What was tested and why

The pinned golang image of 17 Dockerfiles and of scripts/release.py moved to golang:1.27.4-alpine by index digest (GO-2026-6859, CVE-2026-97054). This run checks that every Dockerfile still obeys the pin rules (rule D1 among them: release.py names the same Go image as the Go Dockerfiles) and that the unit tests of the pin checker and the release script pass.

## How it was run

scripts/check-dockerfile-pins.py over the checkout, then python3 -m unittest for scripts/test_check_dockerfile_pins.py and scripts/test_release.py. Python 3.13, no Docker needed.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 40, failed 0, skipped 0 (tests); exit code 0; duration 0.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/check-dockerfile-pins.py && cd scripts && python3 -m unittest test_check_dockerfile_pins test_release

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192542Z_security-scan_c9b6587`
