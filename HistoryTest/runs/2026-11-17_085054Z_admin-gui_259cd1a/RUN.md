# 2026-11-17_085054Z_admin-gui_259cd1a — Windows native tests of the four gateways (admin GUI checklist A) + govulncheck

- **Date (UTC) / duration:** 2026-11-17T08:50:54Z / not recorded
- **Requested by / task or thread:** Run admin checks, soak and real-model tests
- **Commit / branch / PR:** 259cd1a / claude/project-thread-pz0e6b
- **Area / components under test:** admin-gui (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Checklist batch5 section A on the Windows PC: Go vet and tests (incl. the 9 named admin tests), Rust cargo test, TypeScript npm test, Python unittest, govulncheck.

## How it was run

adm1-run.cmd (source tar 259cd1a, sha256 07de24e9...); Python re-run in adm2 with aiohttp 3.14.5 in a run venv (first attempt had no aiohttp).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\adm\logs, logs2` on 2026-11-17T09:15:04Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go vet 0, go test all ok (internal/gateway 119 s); 9/9 named admin tests PASS; Rust all test results ok; TypeScript 64 pass 0 fail; Python 42 OK (adm2; adm1 failed to import aiohttp, an environment gap, not a code failure). govulncheck: 1 Go standard library finding GO-2026-6859 in net/http of the PC toolchain go1.27.3, fixed in go1.27.4; no finding in modules.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

adm1 Python: ModuleNotFoundError aiohttp (PC Python had no aiohttp). Fixed by a run venv in adm2.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `259cd1a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/adm1-native/a-go-named.txt`: log of the run
- `logs/adm1-native/a-go.txt`: log of the run
- `logs/adm1-native/a-govulncheck.txt`: log of the run
- `logs/adm1-native/a-python-adm2.txt`: log of the run
- `logs/adm1-native/a-python.txt`: log of the run
- `logs/adm1-native/a-rust.txt`: log of the run
- `logs/adm1-native/a-ts.txt`: log of the run
- `logs/adm1-native/hash.txt`: log of the run
- `logs/adm1-native/venv-adm2.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085054Z_admin-gui_259cd1a`
