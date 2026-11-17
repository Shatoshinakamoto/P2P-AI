# 2026-11-17_124415Z_load_119d06e — First load run with a real model: two Python nodes, qwen2.5-coder:7b on the host Ollama (AMD GPU) through ollama-guard

- **Date (UTC) / duration:** 2026-11-17T12:44:15Z / 930.0 s
- **Requested by / task or thread:** Run admin checks, soak and real-model tests
- **Commit / branch / PR:** 119d06e / claude/project-thread-pz0e6b
- **Area / components under test:** load (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

MASTER-TODO open item 'a run with a real model' of the load/soak line: the gateway -> attached node -> real backend path under light load (2 clients, 0.5 req/s target, 32 tokens), same model as the Autopilot eval rounds.

## How it was run

rm1-run.cmd: bash scripts/load-soak.sh --real-model qwen2.5-coder:7b --duration 900 --concurrency 2 --rate 0.5 --window 60 --sample 30 -- --allow-status 429,503 --max-error-rate 0.02

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\adm\rm1` on 2026-11-17T13:07:15Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

3917 requests: 9 answered 200 (p50 5.1 s, max 14.5 s), 94 x 502 upstream_error, 3814 x 503 no_capacity (counted as expected refusals, sent fast because refusals return at once). Only the first ~75 s served anything. The host Ollama answered 177 /api/chat calls through the guard, so the nodes did run the model; the gateway had already given up on most of those jobs.

passed 9, failed 94, skipped not counted; duration 930.0 s.

## Failures and analysis

Gateway log: 6 x 'did not acknowledge a job within 5s' and 84 x 'did not heartbeat again after its last answer; out of routing until it does'. While a Python node runs a real inference of about 5 s it neither acknowledges the next job nor heartbeats again within the gateway's grace (GATEWAY_NODE_ACK_TIMEOUT_SEC default 5, added after the partition chaos runs of 2026-11-15), so the gateway marks it departed, fails the request (502 after 5-16 s) and cancels the job, and both nodes flap in and out of routing (no_capacity 503s in between). With the mock backend (answers in ms) this never shows. The desktop-redesign thread saw the same 502 after 5001 ms on the volunteer stack with llama3.2:1b the same day. Next: same run with Go nodes to see whether it is Python-node specific, then a fix (node keeps heartbeating/acking while a job runs, or the gateway counts an in-progress job as liveness).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `119d06e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rm1-real-model/out/load.log`: log of the run
- `logs/rm1-real-model/out/metrics-end.txt`: log of the run
- `logs/rm1-real-model/out/report.json`: log of the run
- `logs/rm1-real-model/out/stack.log`: log of the run
- `logs/rm1-real-model/out/stats.csv`: log of the run
- `logs/rm1-real-model/out/up.log`: log of the run
- `logs/rm1-real-model/run.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124415Z_load_119d06e`
