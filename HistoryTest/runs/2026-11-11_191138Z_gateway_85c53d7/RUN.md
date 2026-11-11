# 2026-11-11_191138Z_gateway_85c53d7 — diagnostics, the step size check, run_python and the lint gate: tests by name

- **Date (UTC) / duration:** 2026-11-11T19:11:38Z / 8.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 85c53d7cd06125ed76a81f34355802ebb442fd94 / claude/project-thread-zbymsc
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The tests around the fix: every checker program fits a runner's argument limit and is valid Python (TestDiagnosticsProgramsFitTheRunner, with the size of each program in the log); the check of a tool's step against the runner's limits (TestSandboxStepFits); the builder's allow-list and path rules; the output parser; the checker programs run with the real python3, node, sh, gcc and go on a small project without importing or running project code; run_python with a real interpreter; the Python line check compared with a real Python; the lint gate of the edit tools.

## How it was run

go test ./internal/gateway -race -count=1 -v -run with the test names, in P2P-AI-Gateways/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 8.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test ./internal/gateway -race -count=1 -v -run 'TestDiagnostics|TestSandboxStepFits|TestBuildDiagnostics|TestParseDiagnostics|TestRunPython|TestBuildRunPython|TestPyQuick|TestEditLint'

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_191138Z_gateway_85c53d7`
