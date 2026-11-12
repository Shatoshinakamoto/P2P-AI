# 2026-11-12_114440Z_volunteer-compare_01a5ee9 — Layout comparison with instant pickup, repeat with error codes

- **Date (UTC) / duration:** 2026-11-12T11:44:40Z / 171.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 01a5ee94ba26a7a0acdeb0d4feeed2925faa43c9 / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (e2e test)
- **Machine:** cloud container

## What was tested and why

Repeat of the comparison after instant pickup (Pheonix chose it 2026-11-12) with the harness now recording the gateway's error code and pacing sequential chats under the per-key limit, to compare with the baseline 2026-11-12_105803Z_volunteer-compare_b1c09bc and to see whether layout A's failure in 2026-11-12_113228Z_volunteer-compare_47942a3 comes back.

## How it was run

scripts/volunteer_compare.sh --replace --seq 20 --duration 20 (layouts A, B, C, mock Ollama, 8 client threads, 5 code jobs). Images as built by run 2026-11-12_113228Z from commit 47942a3; this commit (harness and docs only) changes no image.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 171.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `01a5ee94ba26` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/cmp3_out/A.json`: result file
- `results/cmp3_out/B.json`: result file
- `results/cmp3_out/C.json`: result file
- `results/cmp3_out/compare.md`: result file
- `results/cmp3_out/isolation.json`: result file
- `results/cmp3_out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_114440Z_volunteer-compare_01a5ee9`
