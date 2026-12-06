# 2026-12-06_123416Z_nativebox_ab7ec5b — NB3 on the Windows PC: p2p-nativebox windows-mxc tests, Go MXC confinement tests, runner --check

- **Date (UTC) / duration:** 2026-12-06T12:34:16Z / 20.0 s
- **Requested by / task or thread:** native sandbox build thread (NB3)
- **Commit / branch / PR:** ab7ec5b5 / claude/project-thread-tzb64y
- **Area / components under test:** nativebox (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows MXC backend of p2p-nativebox on the owner's Windows 11 PC: Rust unit tests (MSVC), the helper's own check, the Go windows-mxc confinement tests (workspace write ok; outside write, work-root write, outside read and loopback dial denied; exit code and output pass-through) and p2psandbox --check with P2P_SANDBOX_BACKEND=windows-mxc.

## How it was run

D:\p2p-ai-ci\nb3\nb3-all.cmd (vcvars64 + cargo +stable-x86_64-pc-windows-msvc; go test -run MXC|HelperBackend|Codex|ConfineCheck|ConfinedStep ./internal/sandbox with P2P_SANDBOX_TEST_NATIVEBOX_EXE). Log copied from the PC.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

cargo test 21/21; nativebox check setup_complete true, tier base-container; Go tests 8/8 pass; p2psandbox --check exit 0 (backend windows-mxc, isolation host-os).

passed 31, failed 0, skipped not counted; duration 20.0 s.

## Failures and analysis

None failed. Note: the --check record at this commit said confinement codex-elevated for MXC (a label bug, not a confinement bug); fixed in ea091c50 with TestConfinementNamesTheHelperBackend.

## Verdict: pass

No reason recorded.

## How to reproduce

On Windows 11 with VS Build Tools: run nb3-all.cmd (see command.txt) against the branch.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/nb3-all.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_123416Z_nativebox_ab7ec5b`
