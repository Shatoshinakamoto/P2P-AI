# 2026-11-12_182120Z_windows-vm-scripts_310b9f0 — Windows VM runner scripts: parse check and boot-script logic in PowerShell 7

- **Date (UTC) / duration:** 2026-11-12T18:21:20Z / 7.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 310b9f0c42ece0ec0a1f837506f8de7992bad7db (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm-scripts (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/volunteer/windows/oem/p2p/setup-runner.ps1 and config.ps1: both parse without errors and are ASCII only; config.ps1 -NoSystem with a test CD folder and a test address: a good CD gives exit 0, the expected runner.env (8 lines) and gateway.pub, no temporary file, a log line without any value from the CD; a second line in gateway.id cannot add a setting; spaces are trimmed; every bad value (shell characters, 65 characters, empty, non-ASCII, missing or oversized gateway.id; 63 characters, non-hex or missing key; [REDACTED:private-ip], 1.2.3, ::1, an address with a port) gives exit 2 and an old runner.env is removed; WaitSeconds 0 is refused. The runner.env of the good case is then parsed by the runner's own env-file parser (cmd/p2psandbox/envfile.go): 7 settings accepted.

## How it was run

bash ps_checks.sh from the repository root: ps_checks.ps1 runs in mcr.microsoft.com/powershell:7.4-ubuntu-22.04 pinned by digest sha256:62300a21..., with no network, all capabilities dropped and the scripts mounted read-only; then envfile.go is copied with a small driver into a temporary module and run with Go 1.27.4 on the sample runner.env. Limits: PowerShell 7 on Linux, not Windows PowerShell 5.1, and -NoSystem skips the firewall, the scheduled tasks, the CD and DHCP lookups; those need the VM.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 7.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `310b9f0c42ec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/envcheck/main_test_driver.go`: test project as it was given to the test
- `projects/input/ps_checks.ps1`: test project as it was given to the test
- `projects/input/ps_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182120Z_windows-vm-scripts_310b9f0`
