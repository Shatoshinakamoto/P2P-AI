# 2026-11-11_053018Z_toolkits_d195067 — Tool-calling scorecard, plain vs --assist (3b, llama3.2 1b, coder 7b)

- **Date (UTC) / duration:** 2026-11-11T05:30:18Z / 665.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** d19506737cbd1a2c1e9471fe7f6fd2c765a25428 / not recorded
- **Area / components under test:** toolkits (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Same scorecard as before, each model plain and with --assist (shortlist of 8 tools, examples), to measure the helpers of PRs #260 to #271.

## How it was run

Windows PC, host Ollama, bundle sc2-full.bundle. Logs were first written with colons in their names, which became NTFS alternate streams (the s2-* files are empty); they were extracted with ads.ps1 into s2f-* and s2g-*.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:17:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

qwen2.5:3b 22 to 27 of 30, llama3.2:1b 7 to 9, qwen2.5-coder:7b 29 to 30.

passed not counted, failed not counted, skipped not counted; duration 665.0 s.

## Failures and analysis

Harness: colon in log file names (fixed in later scripts). No product fault.

## Verdict: pass

Measurements complete for all three models.

## How to reproduce

Check out commit `d19506737cbd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/s2/s2-clone.log`: log of the run
- `logs/s2/s2-done.txt`: log of the run
- `logs/s2/s2-llama3.2`: log of the run
- `logs/s2/s2-pull.log`: log of the run
- `logs/s2/s2-qwen2.5`: log of the run
- `logs/s2/s2-qwen2.5-coder`: log of the run
- `logs/s2/s2-sha.txt`: log of the run
- `logs/s2/s2f-done.txt`: log of the run
- `logs/s2/s2f-llama3.2_1b-assist.txt`: log of the run
- `logs/s2/s2f-llama3.2_1b-plain.txt`: log of the run
- `logs/s2/s2f-qwen2.5-coder_7b-assist.txt`: log of the run
- `logs/s2/s2f-qwen2.5-coder_7b-plain.txt`: log of the run
- `logs/s2/s2f-qwen2.5_3b-assist.txt`: log of the run
- `logs/s2/s2f-qwen2.5_3b-plain.txt`: log of the run
- `logs/s2/s2g-c7a.txt`: log of the run
- `logs/s2/s2g-c7p.txt`: log of the run
- `logs/s2/s2g-done.txt`: log of the run
- `logs/s2/s2g-l1a.txt`: log of the run
- `logs/s2/s2g-l1p.txt`: log of the run
- `logs/s2/s2g-q3a.txt`: log of the run
- `logs/s2/s2g-q3p.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_053018Z_toolkits_d195067`
