# 2026-11-12_065233Z_load_ef510fd — Load test after the fix: two Python nodes, 8 clients, 120 s (sheds load cleanly)

- **Date (UTC) / duration:** 2026-11-12T06:52:33Z / 121.5 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** ef510fd988a6e0fa9adcb6acfc7c8dd991b8c986 / local/load-test
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Same load as run 2026-11-12_064910Z_load_1e01729 on the gateway with the busy-node fix (commit 739d9cb, harness ef510fd). Pass when: no answer other than 200 and 503 (429/503 are load shedding), at most 1 % errors, and at least 1.8 successful requests a second, which is what two Python nodes at their default 60 jobs a minute can serve.

## How it was run

docker compose -p p2p-load -f deploy/compose.yml -f deploy/compose.multi.yml -f deploy/compose.load.yml --env-file <throwaway env> up --build --wait (gateway image rebuilt from this commit); scripts/load_test.py --gateway http://127.0.0.1:18080 --model mock-model:1b --concurrency 8 --duration 120 --keys 2 --window 10 --allow-status 429,503 --min-ok-rps 1.8

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 121.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out this commit, start the stack as above, run the same command.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_065233Z_load_ef510fd`
