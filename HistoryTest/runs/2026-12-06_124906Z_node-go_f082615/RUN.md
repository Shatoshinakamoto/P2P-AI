# 2026-12-06_124906Z_node-go_f082615 — Go sandbox package + p2psandbox tests through p2p-nativebox (non-root)

- **Date (UTC) / duration:** 2026-12-06T12:49:06Z / 15.4 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** f0826153835d883efec9107ba2e87bdda2e102e4 / claude/project-thread-tzb64y
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The Go sandbox runner suite with P2P_SANDBOX_TEST_NATIVEBOX set, so the native tests (confined steps, secret read, socket, setsid escape) run through p2p-nativebox as a non-root user; plus cmd/p2psandbox.

## How it was run

go test -count=1 ./internal/sandbox/ ./cmd/p2psandbox/ as nbtest via su wrapper

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 40, failed 0, skipped 0 (tests); exit code 0; duration 15.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

as a non-root user: P2P_SANDBOX_TEST_NATIVEBOX=/abs/p2p-nativebox go test -count=1 -v ./internal/sandbox/ ./cmd/p2psandbox/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_124906Z_node-go_f082615`
