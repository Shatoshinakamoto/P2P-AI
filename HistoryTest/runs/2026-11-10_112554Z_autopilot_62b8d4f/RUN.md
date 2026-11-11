# 2026-11-10_112554Z_autopilot_62b8d4f — Autopilot and Auto Improve end to end on the PC, real model (e9, 62b8d4f)

- **Date (UTC) / duration:** 2026-11-10T11:25:54Z / 1518.0 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** 62b8d4f29b5dd5d5cd05c8245af1397f28f98e54 / not recorded
- **Area / components under test:** autopilot (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Real end-to-end run of the experimental Autopilot and Auto Improve features: a full stack (Go gateway, Go node, sandbox, bundled Ollama) in Docker on the test PC with a real model, no mock. Autopilot gets a tiny project with a bug in calc.py and a failing unit test, must fix it through agent runs whose writes need approval, and stops when the acceptance check passes in the sandbox. The run also checks refusals (features off, no checks, shell string as a check), the dossier, the kill switch and Auto Improve proposals.

## How it was run

Batch script run-autopilot-e2e9.cmd on the PC (launched by run-ap9-after8.cmd): clone the bundle of the commit, generate a throw-away .env, docker compose (compose.yml + compose.ollama.yml, project ap-e2e, no host ports), pull and warm the model, then deploy/smoke_autopilot.py inside the stack. Gateway Auto-approve was on (throw-away stack). projects/input is the test project as the smoke script creates it at this commit; projects/output is that project with calc.py replaced by the final file the smoke script read back from the node and printed in the log (section evidence/final-calc.py of ap-e2e.log).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\ap9 on the test PC, handed over in /mnt/project-files/history-in/autopilot/ap9-62b8d4f` on 2026-11-11T09:20:20Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

23 of 23 checks passed. Mission ended completed, reason checks_passed, after 1 cycle; 2 writes auto-approved; 4 tool calls; 4539 tokens. Re-checked in the cloud on 2026-11-11: the unit tests of projects/input fail (1 failure) and those of projects/output pass.

passed 23, failed 0, skipped 0; duration 1518.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

All 23 checks of the smoke script passed (last line of logs/ap9-62b8d4f/ap-e2e.log).

## How to reproduce

On a machine with Docker: check out 62b8d4f, set the variables listed in docs/commands/smoke-autopilot.md, start the stack with deploy/compose.yml and deploy/compose.ollama.yml and run deploy/smoke_autopilot.py as that page describes. A CPU run with a 7B model takes 25 minutes or more.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ap9-62b8d4f/about.txt`: log of the run
- `logs/ap9-62b8d4f/ap-clone.log`: log of the run
- `logs/ap9-62b8d4f/ap-config.log`: log of the run
- `logs/ap9-62b8d4f/ap-done.txt`: log of the run
- `logs/ap9-62b8d4f/ap-e2e.log`: log of the run
- `logs/ap9-62b8d4f/ap-env.log`: log of the run
- `logs/ap9-62b8d4f/ap-models.log`: log of the run
- `logs/ap9-62b8d4f/ap-ollama.log`: log of the run
- `logs/ap9-62b8d4f/ap-pull.log`: log of the run
- `logs/ap9-62b8d4f/ap-sha.txt`: log of the run
- `logs/ap9-62b8d4f/ap-stack.log`: log of the run
- `logs/ap9-62b8d4f/ap-up.log`: log of the run
- `logs/ap9-62b8d4f/ap-warm.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/diff.patch`: unified diff from the test project (input) to the finished project (output)
- `projects/input/calc.py`: test project as it was given to the test
- `projects/input/test_calc.py`: test project as it was given to the test
- `projects/output/calc.py`: finished project after the run
- `projects/output/test_calc.py`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_112554Z_autopilot_62b8d4f`
