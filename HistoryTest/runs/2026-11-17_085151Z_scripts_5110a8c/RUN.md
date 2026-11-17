# 2026-11-17_085151Z_scripts_5110a8c — Script tests touched by the gateway retirement, compared with main

- **Date (UTC) / duration:** 2026-11-17T08:51:51Z / 7.9 s
- **Requested by / task or thread:** decide-gateway-language-parity
- **Commit / branch / PR:** 5110a8c3a2b4a9a76afe3e7fe44f06ebf81c7927 / claude/project-thread-et91s1
- **Area / components under test:** scripts (unit test)
- **Machine:** cloud container

## What was tested and why

Release image list (Go gateway only), API docs check, docs bundle, Dockerfile pins, SAST gate, p2p.py runner, compose hardening and mock Ollama tests. Any test that fails on the branch is also run on origin/main 56e497b to tell new failures from old ones.

## How it was run

A wrapper script runs each test with python3 -I on this checkout; on a failure it runs the same test in a worktree of origin/main. Then check_api_docs.py on both and build_docs_bundle.py --check.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 141, failed 3, skipped 0 (tests); exit code 1; duration 7.9 s.

## Failures and analysis

Three tests fail the same way on main 56e497b, so none is caused by this change: test_release (test_peer_node_lists_every_sandbox_image_with_the_setup_script_names), test_check_api_docs (test_real_repository_is_fully_documented: 10 /v1/reach/* rendezvous routes undocumented, same count on main) and test_check_dockerfile_pins (test_repository_dockerfiles_pass). They belong to other work and are listed as follow-ups.

## Verdict: partial

The command ended with exit code 1.

## How to reproduce

git worktree add /tmp/main-wt origin/main && bash script_tests.sh /tmp/main-wt (the wrapper is in this run's artifacts)

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/script_tests.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085151Z_scripts_5110a8c`
