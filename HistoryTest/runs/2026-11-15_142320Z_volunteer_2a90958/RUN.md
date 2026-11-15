# 2026-11-15_142320Z_volunteer_2a90958 — setup.ps1 real start on the PC after the stderr fix: tests 6 of 6, stack and chat pass

- **Date (UTC) / duration:** 2026-11-15T14:23:20Z / 120.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 2a90958dc6143f08f62586968dde56566a5532cc / PR #493
- **Area / components under test:** volunteer (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

After the fix: the launcher tests (now 6) in both shells, then a real start through setup.ps1 with output redirected, the printed curl hint with --ssl-no-revoke, the stack check and a plain docker compose down.

## How it was run

Fixed setup.ps1 (sha256 da70b889...) and test (fb26ab28...) copied and their hashes checked on the PC; python -I scripts/test_volunteer_setup_ps1.py; .\setup.ps1 --force --models llama3.2:1b *> log; bash rs1-ps1-check.sh (artifact).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Launcher tests 6 of 6 in Windows PowerShell 5.1 and PowerShell 7.7. setup.ps1 exit 0: host Ollama used, probes isolated, the hint printed 'curl --ssl-no-revoke --cacert ...'. That curl call made a key (201); the same call without --ssl-no-revoke failed with curl exit 60, confirming the reason for the hint. Stack check 4 of 4, chat 2450 ms. docker compose down exit 0, volumes kept (bench-ollama-models untouched).

passed 11, failed 0, skipped not counted; duration 120.0 s.

## Failures and analysis

None. Note: the key named hint-check made by the curl check stays in this test gateway's data volume.

## Verdict: pass

No reason recorded.

## How to reproduce

On Windows: python -I scripts/test_volunteer_setup_ps1.py; cd deploy/volunteer; .\setup.ps1 --models llama3.2:1b; then see rs1-ps1-check.sh

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs1-ps1-check.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs1-ps1-check.log`: log of the run
- `logs/rs1-ps1-e2e2.log`: log of the run
- `logs/rs1-ps1c.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_142320Z_volunteer_2a90958`
