# 2026-11-12_095624Z_ingress-gencert_ba2cf02 — ingress gencert: certificates pass strict verifiers (script attached)

- **Date (UTC) / duration:** 2026-11-12T09:56:24Z / 0.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ba2cf023656651dff3f905671b0ad42788de8653 / claude/project-thread-zbymsc
- **Area / components under test:** ingress-gencert (e2e test)
- **Machine:** cloud container

## What was tested and why

Same check as run 2026-11-12_095551Z_ingress-gencert_ba2cf02, repeated with the check script attached: a fresh certificate from the rebuilt ingress image is accepted by openssl verify -x509_strict and by a Python 3.13 default (strict) TLS client.

## How it was run

Build deploy/Dockerfile.ingress, run gencert with no network, then openssl verify -x509_strict and a loopback TLS handshake in Python. The script is projects/input/strict_check.sh; run it from the repo root with bash.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ba2cf0236566` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/strict_check.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_095624Z_ingress-gencert_ba2cf02`
