# 2026-11-12_175806Z_node-windows-portability_733ca15 — Go node module tests on Windows: compose broker policy check with CRLF, web runner test skip

- **Date (UTC) / duration:** 2026-11-12T17:58:06Z / 6.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 733ca156896a0475a4f6899a4b417e432a71bf65 (plus uncommitted changes) / PR #441
- **Area / components under test:** node-windows-portability (unit test)
- **Machine:** cloud container

## What was tested and why

Two Go node module tests failed on the PC's Windows checkout (PC run rd30, reported by the PC thread): composebroker TestPolicyMatchesGateway (Git for Windows checks both policy files out with CRLF, and the test compared bytes) and webrunner TestBrowseCommandLine (the web runner runs only in its Linux image and refuses non-POSIX program paths, so a Windows temp folder cannot stand for them). The policy test now ignores line endings; the web runner test skips on Windows. This run reproduces the CRLF checkout in a scratch copy (the test passes), checks a real difference is still found, vets both packages for Windows and runs their Linux tests.

## How it was run

bash crlf_policy.sh (GOTOOLCHAIN=go1.27.4): scratch copy of the node module and the gateway's compose_policy.go, both policy files converted to CRLF, go test -run TestPolicyMatchesGateway; one added line must make it fail; GOOS=windows go vet; go test of both packages.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 6.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `733ca156896a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/crlf_policy.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_175806Z_node-windows-portability_733ca15`
