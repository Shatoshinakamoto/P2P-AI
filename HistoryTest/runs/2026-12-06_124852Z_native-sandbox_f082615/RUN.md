# 2026-12-06_124852Z_native-sandbox_f082615 — Built-in native sandbox e2e on Linux: gateway + Go node + p2psandbox linux-native

- **Date (UTC) / duration:** 2026-12-06T12:48:52Z / 3.7 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** f0826153835d883efec9107ba2e87bdda2e102e4 / claude/project-thread-tzb64y
- **Area / components under test:** native-sandbox (e2e test)
- **Machine:** cloud container

## What was tested and why

End-to-end check that a project's Linux copy is placed on a p2psandbox runner in linux-native mode (p2p-nativebox: Landlock, seccomp, namespaces) with no container, and that workspace tools run confined: read inside the copy, no read or write outside, no loopback connection.

## How it was run

scripts/native_sandbox_e2e.py --helper <release build of p2p-nativebox>, run as the non-root user nbtest in the cloud container (wrapper: su with a printf %q argv); real Go gateway and Go node built from this commit; mock Ollama.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 3.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cargo build --release --locked (P2P-AI-Nodes/nativebox); as a non-root user: python3 scripts/native_sandbox_e2e.py --helper /abs/path/p2p-nativebox

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_124852Z_native-sandbox_f082615`
