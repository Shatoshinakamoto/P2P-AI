# 2026-11-23_110642Z_sharded_c685296 — PC: session slots (2 sessions per tail worker) on the RX 7900 XT with qwen2.5:3b, plus test_mtls on Windows

- **Date (UTC) / duration:** 2026-11-23T11:06:42Z / not recorded
- **Requested by / task or thread:** rank 10 session slots
- **Commit / branch / PR:** c6852960 / claude/project-thread-2jylpu
- **Area / components under test:** sharded (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Rank 10: a tail stage with 2 session slots shares one copy of the weights; two sessions interleaved step by step on slots 0 and 1 must give exactly the tokens of lone runs (KV isolation), a slot's position is its own, the slot count is bounded; the real split still equals single-node llama.cpp. test_mtls case 32 (numbered 26 in the tested tree, renumbered in a later comment-only change): two heads served at the same time over mTLS (rendezvous), the same plan opened twice at once is served once, slot guards, --sessions parsing.

## How it was run

Maintainer PC (Windows, MSYS2 mingw64 GCC, Ninja). Tree: git archive of c6852960 (P2P-AI-Distributed/CPP, sha256 ea13e5d9...6040) extracted to D:/p2p-ai-ci/r10/src; cmake -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON -DP2PGPU_ENABLE_MTLS=ON with the pinned llama.cpp tree already used by the s2 build (P2PGPU_LLAMA_SOURCE_DIR). Built test_sharded, test_mtls, p2p_stage_worker. Ran hidden at BelowNormal priority (r10.sh via s2/lowrun.ps1). Model: Ollama blob of qwen2.5:3b (qwen2, 36 layers), sha256 5ee4f07c...caa6 pinned; both stages on Vulkan0 (AMD Radeon RX 7900 XT), split 18:18, CPU llama.cpp baseline on.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test_mtls 378 passed 0 failed (Windows build; POSIX-only cases are not compiled there). test_sharded 156 passed 0 failed: baseline and split both ' Paris. The capital of Germany is Berlin. The capital of' (12 tokens, 2.65 s, 4.52 tokens/s); 'session slots: 2 interleaved sessions match lone runs (6 steps each), tail kv 18874368 bytes for 2 slots' (twice one slot's KV). Build 948 steps, exit 0.

passed 534, failed 0, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

Both suites passed on the PC GPU with the real model; slot isolation verified token for token.

## How to reproduce

bash D:/p2p-ai-ci/r10/r10.sh (MSYS2), or: cmake as above; P2PGPU_TEST_MODEL=<qwen2.5:3b gguf> P2PGPU_TEST_MODEL_SHA256=<sha> P2PGPU_TEST_STAGE_BACKEND=vulkan ./test_sharded; ./test_mtls

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/r10.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r10-build.log`: log of the run
- `logs/r10-mtls.log`: log of the run
- `logs/r10-sharded.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_110642Z_sharded_c685296`
