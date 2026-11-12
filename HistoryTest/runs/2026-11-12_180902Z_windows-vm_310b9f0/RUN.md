# 2026-11-12_180902Z_windows-vm_310b9f0 — Windows VM entry wrapper: configuration CD and runner port

- **Date (UTC) / duration:** 2026-11-12T18:09:02Z / 39.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 310b9f0c42ece0ec0a1f837506f8de7992bad7db (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

The container entry wrapper of the Windows VM image (deploy/volunteer/windows/p2p-windows-entry.sh) in the rebuilt p2p-ai/windows-vm:dev image: every refusal case (bad settings, USER_PORTS set by the operator, a bad gateway id, a key path outside /keys or with traversal, a missing or non-hex key), the prepare-mode marker, and in run mode the read-only configuration CD (label P2PCONFIG, gateway.id and gateway.pub with CRLF, staging folder removed) and the forwarded runner port 7400 that reach dockur's entry, which is replaced by a stub that prints its environment.

## How it was run

bash wrapper_cases.sh from the repository root: docker run of p2p-ai/windows-vm:dev with the wrapper as entry point and a stub in place of dockur's /run/entry.sh; key volumes with a good, a non-hex and no key; each case checks the exit code and the lines the stub prints. No VM starts and nothing is downloaded.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 39.9 s.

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
- `projects/input/wrapper_cases.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_180902Z_windows-vm_310b9f0`
