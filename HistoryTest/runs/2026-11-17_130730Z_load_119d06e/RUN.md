# 2026-11-17_130730Z_load_119d06e — Real-model load run 2: two Go nodes, qwen2.5-coder:7b on the host Ollama, 5 minutes

- **Date (UTC) / duration:** 2026-11-17T13:07:30Z / 330.0 s
- **Requested by / task or thread:** Run admin checks, soak and real-model tests
- **Commit / branch / PR:** 119d06e / claude/project-thread-pz0e6b
- **Area / components under test:** load (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Same as run 1 (2026-11-17_124415Z_load_119d06e) with Go nodes, to see whether the liveness stall is Python-node specific.

## How it was run

rm2-run.cmd: bash scripts/load-soak.sh --lang go --real-model qwen2.5-coder:7b --duration 300 --concurrency 2 --rate 0.5 --window 60 --sample 30 -- --allow-status 429,503 --max-error-rate 0.02

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\adm\rm2` on 2026-11-17T13:19:03Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

1487 requests: 2 x 200 (7.4 s), 48 x 502, 1437 x 503 no_capacity. Not Python specific: the Go nodes show the same cycle.

passed 2, failed 48, skipped not counted; duration 330.0 s.

## Failures and analysis

Gateway log: 26 x 'did not heartbeat again after its last answer' (0 unacknowledged). Cycle per node: routed, a job is handed over in the held heartbeat answer, about 6 s later (ack 5 s + the hold) the gateway marks the node departed and fails the job (502 after 4-9 s), the node's next heartbeat comes about 20 s later and it is routed again. So with a real model each node's next heartbeat after taking a job is delayed well past the gateway's silent-answer grace, on both node implementations; the guard log has no timings, so whether the delay is in the node's housekeeping calls to the backend while it generates or elsewhere is not yet known. Mock backends answer in milliseconds, which is why the chaos/soak runs never hit it.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `119d06e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rm2-real-model-go/out/load.log`: log of the run
- `logs/rm2-real-model-go/out/metrics-end.txt`: log of the run
- `logs/rm2-real-model-go/out/report.json`: log of the run
- `logs/rm2-real-model-go/out/stack.log`: log of the run
- `logs/rm2-real-model-go/out/stats.csv`: log of the run
- `logs/rm2-real-model-go/out/up.log`: log of the run
- `logs/rm2-real-model-go/run.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_130730Z_load_119d06e`
