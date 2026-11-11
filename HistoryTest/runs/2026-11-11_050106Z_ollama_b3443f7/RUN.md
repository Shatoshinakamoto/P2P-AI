# 2026-11-11_050106Z_ollama_b3443f7 — Host Ollama behind the ollama-guard proxy (PR #237)

- **Date (UTC) / duration:** 2026-11-11T05:01:06Z / 100.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** b3443f706805dc00a1376508a42f2b40a51d7804 / not recorded
- **Area / components under test:** ollama (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Stack that uses the Ollama installed on the host through the ollama-guard proxy (deploy/compose.host-ollama.yml): real-model toolkits e2e, and that the guard refuses pull and delete.

## How it was run

Windows PC, Docker Desktop, host Ollama 0.40.16 with qwen2.5:14b. Bundle ho-full.bundle. Host /api/tags saved before and after; toolkits e2e; a POST to /api/pull and /api/delete through the guard.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:17:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

32/32 checks passed; GPU used (ollama ps about 59%/41% CPU/GPU); host model list unchanged (tags before and after equal).

passed 32, failed 0, skipped not counted; duration 100.0 s.

## Failures and analysis

The pull/delete probe in ho-deny.log is a Python SyntaxError from cmd quoting (harness fault). The same probe re-run with a script file in the fns run returned 403 and 403.

## Verdict: pass

All product checks passed; the one broken probe was a harness quoting error and was re-verified later.

## How to reproduce

Check out commit `b3443f706805` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ho/ho-clone.log`: log of the run
- `logs/ho/ho-deny.log`: log of the run
- `logs/ho/ho-done.txt`: log of the run
- `logs/ho/ho-e2e.log`: log of the run
- `logs/ho/ho-env.log`: log of the run
- `logs/ho/ho-guard.log`: log of the run
- `logs/ho/ho-host-version.txt`: log of the run
- `logs/ho/ho-plan.txt`: log of the run
- `logs/ho/ho-ps.txt`: log of the run
- `logs/ho/ho-pull.log`: log of the run
- `logs/ho/ho-sha.txt`: log of the run
- `logs/ho/ho-stack.log`: log of the run
- `logs/ho/ho-tags-after.json`: log of the run
- `logs/ho/ho-tags-before.json`: log of the run
- `logs/ho/ho-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_050106Z_ollama_b3443f7`
