# 2026-11-23_065913Z_split-sessions_d6d61cd — Maintainer PC, Windows Vulkan: split sessions through the gateway, 0.5B pass with a workaround, 32B refused by the 8 GiB

- **Date (UTC) / duration:** 2026-11-23T06:59:13Z / not recorded
- **Requested by / task or thread:** split sessions S5 thread
- **Commit / branch / PR:** d6d61cd2 / claude/project-thread-6ls8ie
- **Area / components under test:** split-sessions (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The S5 gateway-started split session on real Windows GPUs: the native Windows stage programs and p2pshard behind the Go gateway.

## How it was run

Remote session on the maintainer PC at commit d6d61cd2: MSYS2 build (OpenSSL 3.6.5, gcc 16.2.0), Go 1.27.3, Python 3.14.10. Head on Vulkan0, tail on Vulkan1.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build 990/990; test_mtls 308/0; ctest 17/17; test_sharded 139/0; Go shard 14 pass, 2 skipped on Windows. 0.5B split 12: 11 of 11 e2e checks, tail load 3.0 s, first answer 13.1 s, second 4.5 s, 234 MiB of weights on Vulkan1. 32B split 46: failed.

passed 1450, failed 1, skipped 2.

## Failures and analysis

1) The stage programs refused owner-only files whose DACL carried OWNER RIGHTS (S-1-3-4), which Windows adds on files in user folders; the 0.5B e2e passed only with an icacls wrapper that removed it. 2) The 32B tail refused the model: 'model file exceeds max_model_bytes' (fixed 8 GiB cap). Both are product faults, fixed in f0039dc4 (OWNER RIGHTS accepted when the owner is trusted; --max-model-bytes, passed by p2pshard and the e2e script). A PC re-run on the new head is pending.

## Verdict: partial

Unit suites and the 0.5B path passed, but only with a test workaround, and the 32B path failed.

## How to reproduce

On the PC: build with MSYS2, then python scripts/split_session_e2e.py with the model and --split, as in docs/commands/split-session-e2e.md

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_065913Z_split-sessions_d6d61cd`
