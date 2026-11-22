# 2026-11-22_230000Z_pc-host_7fe2826 — Crash diagnosis of the soak host (25 unexpected shutdowns in 60 days)

- **Date (UTC) / duration:** 2026-11-22T23:00:00Z / not recorded
- **Requested by / task or thread:** admin checks, soak and real-model tests thread
- **Commit / branch / PR:** 7fe2826b68a7a59a0e8b59b622a0d7914402e1e6 / not recorded
- **Area / components under test:** pc-host (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Find why both 24 h soaks on the owner's PC ended in a host crash, and whether anything in the P2P-AI stack contributes.

## How it was run

Read-only PowerShell script (attached): System event log (Kernel-Power 41 with BugcheckCode, 1001, 6008, WHEA), RAM modules, page file, drivers, third-party kernel drivers, .wslconfig, Docker settings, power plan. Minidumps are listed but not readable without admin.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

25 unexpected shutdowns since 2026-09-26, most of them on days with no P2P-AI run. 21 have no bugcheck (BugcheckCode 0), 17 of those with SleepInProgress 6. Bugchecks: 0x9F (11-04), 0xEF CRITICAL_PROCESS_DIED (11-18 04:00Z, first soak), 0x50 PAGE_FAULT_IN_NONPAGED_AREA (11-18 05:27Z), 0x1A MEMORY_MANAGEMENT P1=0x404 (11-22 05:20Z, second soak). No WHEA events. Host: Ryzen 9 5900X, B550, 4 DIMMs of two kits (2x32 GB + 2x16 GB F4-3200C16) at 3200 MT/s 1.2 V, Ryzen Master driver loaded, two AMD GPUs, VirtualBox drivers next to Hyper-V/WSL2. WSL2 capped at 48 GB / 20 CPUs; the soak stack used under 0.5 GB. Power plan sleeps after 10 idle minutes; hybrid sleep on but not supported with the hypervisor.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Most likely cause: memory instability (0x1A/0x50 page-table and non-paged faults with no WHEA) from four mixed dual-rank DIMMs at their XMP profile on Zen 3, possibly a Curve Optimizer/PBO setting (Ryzen Master present). Second pattern: hangs or power loss during sleep transitions. Our stack is not the cause: the crashes predate the soaks and happen without them, and the soak's containers are tiny. Our fix: load_test.py now keeps a partial report every window and asks Windows not to idle-sleep during a run.

## Verdict: partial

diagnosis only; minidumps need admin to read

## How to reproduce

Run the attached crashdiag.ps1 as the PC user; run elevated to also copy C:\Windows\Minidump.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/crashdiag.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/crash-diag.txt`: log of the run
- `logs/power-settings.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_230000Z_pc-host_7fe2826`
