# 2026-12-06_203025Z_licence_400846d — LIC-7b: gateway licence attestations + full gateway Go suite (race on the new tests)

- **Date (UTC) / duration:** 2026-12-06T20:30:25Z / 141.7 s
- **Requested by / task or thread:** licence routing thread (LIC-7b)
- **Commit / branch / PR:** 400846d3e7a51b346637b2cf3928fc5c00fdf1ac / not recorded
- **Area / components under test:** licence (unit test)
- **Machine:** cloud container

## What was tested and why

go vet; go test ./... in P2P-AI-Gateways/Go (incl. TestLicenceAttestationFillsMissingLicence, OnlyFromListedNodes, CatalogueWins, RecordLicenceAttestationRules, LicenceAttestersConfig, LicencePoolRouting); go test -race on the attestation tests

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 2 (packages); exit code 0; duration 141.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `400846d3e7a5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_203025Z_licence_400846d`
