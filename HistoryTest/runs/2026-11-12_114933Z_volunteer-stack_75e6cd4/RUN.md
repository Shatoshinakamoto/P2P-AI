# 2026-11-12_114933Z_volunteer-stack_75e6cd4 — Volunteer setup: TLS file modes set in a container; Linux end to end

- **Date (UTC) / duration:** 2026-11-12T11:49:33Z / 33.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 75e6cd4022ab2aafe1069a297342a39e3e0d4dd6 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** cloud container

## What was tested and why

PC run rd14 (2026-11-12) found the Windows gateway restarting with 'cannot load TLS certificate/key pair: open /tls/tls.key: permission denied': Docker Desktop keeps the Linux modes of container-written files apart from NTFS, so setup.sh's host chmod did nothing. setup.sh now sets the modes inside the ingress container. This run checks the new step (projects/input/test_tls_modes.sh: as gencert leaves the files, UID 10001 cannot read the key; after the step it reads the server key and not the CA key; tls/ and the CA key keep 700 and 600) and the whole Linux stack with the new e2e check (UID 10001 reads tls/server/tls.key, not tls/ca/ca.key).

## How it was run

bash projects/input/test_tls_modes.sh, then scripts/volunteer_stack_e2e.sh --replace --no-build (mock Ollama, images from run 2026-11-12_113228Z, commit 47942a3 code; this commit changes only setup.sh and the e2e script). The Windows path itself needs the PC re-run (V1-V3).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 33.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `75e6cd4022ab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/test_tls_modes.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_114933Z_volunteer-stack_75e6cd4`
