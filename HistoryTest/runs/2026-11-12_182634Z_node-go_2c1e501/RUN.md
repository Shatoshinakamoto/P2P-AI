# 2026-11-12_182634Z_node-go_2c1e501 — Go node tests (go test ./...) on Windows

- **Date (UTC) / duration:** 2026-11-12T18:26:34Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 2c1e501 / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Go node tests (go test ./...) on Windows

## How it was run

Fresh git-bundle clone (default autocrlf=true) in D:\p2p-ai-ci on the Windows PC, Go 1.27.3; no Docker. Raw logs archived under logs/; whoami output reduced to the integrity label.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Packages ok except composebroker and webrunner.

passed 0, failed 2, skipped not counted.

## Failures and analysis

composebroker TestPolicyMatchesGateway fails on CRLF (autocrlf=true; test fault). webrunner TestBrowseCommandLine fails: browser paths must be absolute (POSIX-only test). Both fixed in 81db6ec2. Go gateway tests were not run: relative log-path error in the PC harness.

## Verdict: fail

Two test-side Windows failures, not product faults.

## How to reproduce

Build a bundle of commit 2c1e501, clone it on Windows and run the test commands shown in the logs.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd30-2c1e501/about.txt`: log of the run
- `logs/rd30-2c1e501/rd30-cargo.log`: log of the run
- `logs/rd30-2c1e501/rd30-clone.log`: log of the run
- `logs/rd30-2c1e501/rd30-cpp.log`: log of the run
- `logs/rd30-2c1e501/rd30-done.txt`: log of the run
- `logs/rd30-2c1e501/rd30-embed-cpp.log`: log of the run
- `logs/rd30-2c1e501/rd30-embed-go.log`: log of the run
- `logs/rd30-2c1e501/rd30-embed-python.log`: log of the run
- `logs/rd30-2c1e501/rd30-embed-rust.log`: log of the run
- `logs/rd30-2c1e501/rd30-embed-typescript.log`: log of the run
- `logs/rd30-2c1e501/rd30-env.log`: log of the run
- `logs/rd30-2c1e501/rd30-hash.txt`: log of the run
- `logs/rd30-2c1e501/rd30-node-go.log`: log of the run
- `logs/rd30-2c1e501/rd30-pip.log`: log of the run
- `logs/rd30-2c1e501/rd30-sha.txt`: log of the run
- `logs/rd30-2c1e501/rd30-ts-npmci.log`: log of the run
- `logs/rd30-2c1e501/rd30-ts.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182634Z_node-go_2c1e501`
