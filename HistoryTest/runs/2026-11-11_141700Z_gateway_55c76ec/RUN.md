# 2026-11-11_141700Z_gateway_55c76ec — Python line check compared with a real Python: every file on sys.path that Python compiles

- **Date (UTC) / duration:** 2026-11-11T14:17:00Z / 24.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 55c76ecc5b1dacfc32e1edde950095f585d93a06 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The promise of pyQuickCheck (py_quick.go): it never reports a file that Python accepts, and it reports the two breakages of the Autopilot eval round 2 wherever Python reports them. The test asks a real python3 which files it compiles (here every .py file in every folder on sys.path, P2P_PYQUICK_FULL=1) and for up to 800 copies broken in the two ways (a line break written as backslash-n after a line ending with a colon; the body's indentation removed), each with Python's own verdict.

## How it was run

env P2P_PYQUICK_FULL=1 go test ./internal/gateway -run TestPyQuickCheckAgainstPython -count=1 -v in P2P-AI-Gateways/Go. Cloud container, Linux, python3 of the container (version in environment.md). Python is started with -I and only reads files of its own installation; nothing is written.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 24.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && P2P_PYQUICK_FULL=1 go test ./internal/gateway -run TestPyQuickCheckAgainstPython -count=1 -v (the file count depends on the Python installation)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_141700Z_gateway_55c76ec`
