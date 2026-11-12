# 2026-11-12_181523Z_windows-vm-compose_310b9f0 — Windows VM compose: runner settings, configuration CD and port 7400

- **Date (UTC) / duration:** 2026-11-12T18:15:23Z / 37.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 310b9f0c42ece0ec0a1f837506f8de7992bad7db (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm-compose (integration test)
- **Machine:** cloud container

## What was tested and why

deploy/volunteer/compose.windows.yml with the Windows runner's settings (slice 2b). Static: the resolved file gives the running VM the gateway id, the key path below /keys, the gateway_pub volume read-only and a soft dependency on the own gateway, no published port, SETUID/SETGID only, only win_internal; the prepare step gets no gateway settings and no key volume; a missing P2P_GATEWAY_ID stops Compose; the static hardening check passes. Run: the windows service in run mode with a test key and a small Linux test ISO in place of Windows (no KVM in the cloud, so TCG) becomes healthy, QEMU gets the configuration CD read-only, passt forwards TCP 7400 (and dockur's default 3389), the CD has label P2PCONFIG and only gateway.id and gateway.pub, the staging folder is removed, process 1 has only SETUID/SETGID, the isolation probe of win_internal passes and the running hardening check passes.

## How it was run

bash windows_runner_compose.sh: copies deploy/volunteer to a scratch folder (no secret or env file in the checkout), adds a TEST ONLY overlay (KVM=N, no /dev/kvm, 4 GB, 1 CPU) and a random test password, resolves the files with docker compose config --format json, then docker compose create, fills the gateway_pub and windows_storage volumes (test key, test ISO as custom.iso, the prepared marker), up -d --wait windows, inspects QEMU's and passt's command lines and the CD with isoinfo, runs the probe-windows service and scripts/compose-hardening-check.py --running, and removes everything with down -v.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 37.1 s.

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
- `projects/input/windows_runner_compose.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_181523Z_windows-vm-compose_310b9f0`
