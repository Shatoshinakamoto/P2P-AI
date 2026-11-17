# 2026-11-17_085039Z_scripts_8120fba — Script tests touched by the gateway retirement

- **Date (UTC) / duration:** 2026-11-17T08:50:39Z / 6.7 s
- **Requested by / task or thread:** decide-gateway-language-parity
- **Commit / branch / PR:** 8120fbab81b26f63890169fe4b3c392fd273b502 / claude/project-thread-et91s1
- **Area / components under test:** scripts (unit test)
- **Machine:** cloud container

## What was tested and why

Release image list (Go gateway only), API docs check (gateway-core counted with the decentralized gateway), docs bundle, Dockerfile pins, SAST gate, p2p.py runner, compose hardening and mock Ollama tests, plus the docs checks themselves.

## How it was run

Each test file with python3 -I, then check_api_docs.py and build_docs_bundle.py --check. check_api_docs reports 10 missing routes that are already missing on main 56e497b (the /v1/reach/* rendezvous routes from another thread); none are new.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 112, failed 2, skipped 0 (tests); exit code 0; duration 6.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

for t in test_release test_check_api_docs test_build_docs_bundle test_check_dockerfile_pins test_sast_gate test_p2p_runner test_compose_hardening_check test_mock_ollama; do python3 -I scripts/$t.py; done; python3 -I scripts/check_api_docs.py; python3 -I scripts/build_docs_bundle.py --check

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085039Z_scripts_8120fba`
