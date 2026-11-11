# 2026-11-11_141037Z_security-scan_c61c989 — Windows Go tests (gateway, node), fs-workspace node test, govulncheck

- **Date (UTC) / duration:** 2026-11-11T14:10:37Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** c61c989ec16fb479313ee568923d0ae4ec47e16b / not recorded
- **Area / components under test:** security-scan (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Go vet/test of gateway and node on Windows, the fs-workspace node test, and govulncheck for gateway and node.

## How it was run

Windows PC, host Go 1.27.3, Node 24.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T14:54:11Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway tests: all packages ok except internal/gateway. Node Go tests ok. govulncheck: one finding GO-2026-6859 (net/http, fixed in go1.27.4) in gateway and node.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Gateway: TestDiagnosticsScriptWithRealTools (path reported as src\bad.py with a backslash on Windows) and TestRunPythonWithRealInterpreter (Windows Store python stub banner instead of 42): Windows-specific test/tool issues. fs-workspace: harness error, node --test was given a directory (module not found), not a product result; re-run needed. govulncheck: GO-2026-6859 needs Go 1.27.4.

## Verdict: partial

Windows-only test failures, one harness error and one standard-library advisory remain.

## How to reproduce

Check out commit `c61c989ec16f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gt/tkpc-fsws-node.log`: log of the run
- `logs/gt/tkpc-govuln-gw.log`: log of the run
- `logs/gt/tkpc-govuln-node.log`: log of the run
- `logs/gt/tkpc-gw-go.log`: log of the run
- `logs/gt/tkpc-node-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_141037Z_security-scan_c61c989`
