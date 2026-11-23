# 2026-11-23_070000Z_split-sessions_1a085e5 — Maintainer PC, Windows Vulkan, fixed head: 0.5B and 32B split sessions 11/11 each; compose step blocked by Docker

- **Date (UTC) / duration:** 2026-11-23T07:00:00Z / not recorded
- **Requested by / task or thread:** split sessions S5 thread
- **Commit / branch / PR:** 1a085e5f / claude/project-thread-6ls8ie
- **Area / components under test:** split-sessions (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of the split-session path on both GPUs after the OWNER RIGHTS and model-cap fixes, plus the desktop helper's Docker path.

## How it was run

Remote session on the maintainer PC, commit 1a085e5f checked out detached; incremental Vulkan build; no icacls workaround. Head on RX 7900 XT (Vulkan0), tail on RX 580 (Vulkan1).

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build pass. test_mtls 321/0. ctest 16/17 (sharded_inference and interop_python excluded as before). Go shard + splitlocal 22 pass, 2 skipped (unix-only fakes). 0.5B split 12: 11/11 without the workaround, tail load 3.0 s, answers 4.3 s and 4.2 s, 'Paris, the capital of France, is a city located in'. 32B Q4_K_M split 46: 11/11, model cap raised automatically, tail 5751 MiB on Vulkan1 + 288 MiB KV, tail load 58.1 s, answers 57.2 s and 54.9 s for 7 tokens ('The capital of France is Paris.'); decode about 3-7 tok/s, but about 52-54 s of each answer is the head reloading 46 layers per request (known limitation), about 0.13 tok/s end to end. split-bin folder built; all four programs start with only System32 on PATH. Compose step: not run.

passed 381, failed 1, skipped 2.

## Failures and analysis

1) ctest stage_worker_print_public_key case 2: the worker correctly refused an Everyone-readable seed, but the test expected the POSIX wording; test fixed in c6612cfd. 2) First Go attempt failed TestReadSecret because TMP was on a drive that grants Everyone access (environment); passed with TMP under the user profile. 3) Compose step blocked: Docker Desktop could not start because a Podman Hyper-V machine held the docker_engine pipe.

## Verdict: partial

Both GPU split sessions passed; one test-script failure (fixed) and the Docker compose step still to run.

## How to reproduce

On the PC: python scripts/split_session_e2e.py with the model, --split and the GPU options as in docs/commands/split-session-e2e.md

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_070000Z_split-sessions_1a085e5`
