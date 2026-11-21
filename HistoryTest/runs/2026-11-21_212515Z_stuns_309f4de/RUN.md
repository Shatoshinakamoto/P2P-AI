# 2026-11-21_212515Z_stuns_309f4de — p2preach stuns tests after the Windows key-mode fix

- **Date (UTC) / duration:** 2026-11-21T21:25:15Z / not recorded
- **Requested by / task or thread:** Plan master gateway and STUN opt-out
- **Commit / branch / PR:** 309f4de620c37b75940a275b32d24d754586ed61 / #612
- **Area / components under test:** stuns (unit test)
- **Machine:** cloud container

## What was tested and why

PC local-ci/test-all failed on #612 (3e0842ca, log not visible here). The new stuns tests checked POSIX key modes, which Windows does not have; fixed and re-run.

## How it was run

go test -v -run Stuns ./cmd/p2preach (Linux); GOOS=windows go vet and go test -c (compile only, the PC run is the real check).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All Stuns tests pass on Linux; Windows vet and test compile ok. The PC re-run of local-ci/test-all is still to come.

passed 7, failed 0, skipped not counted.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: partial

No reason recorded.

## How to reproduce

cd P2P-AI-Nodes/Go && go test -run Stuns ./cmd/p2preach

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/p2preach-stuns-tests.log`: log of the run
- `logs/windows-vet-and-compile.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_212515Z_stuns_309f4de`
