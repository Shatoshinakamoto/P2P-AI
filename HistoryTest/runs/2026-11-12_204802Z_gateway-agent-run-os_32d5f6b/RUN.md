# 2026-11-12_204802Z_gateway-agent-run-os_32d5f6b — Agent runs name the operating system they need

- **Date (UTC) / duration:** 2026-11-12T20:48:02Z / 225.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 32d5f6ba63495f88eef4aa51dc85d5a119ed5498 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** gateway-agent-run-os (unit test)
- **Machine:** cloud container

## What was tested and why

POST /v1/agents/runs takes an optional os, linux or windows; the run starts only when the project's copy is on that system and otherwise answers 409 copy_os_mismatch with the sync request that moves it; other values are 400; the run view shows the os. Checks gofmt, vet for three systems, every gateway test with -race, the agent run and Windows tests by name, govulncheck, and five mutations, each of which must make a named test fail.

## How it was run

bash runos_checks.sh with go 1.27.4 in the cloud container; mutations in a mktemp copy of the module.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 57, failed 0, skipped 0 (tests); exit code 0; duration 225.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `32d5f6ba6349` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/runos_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_204802Z_gateway-agent-run-os_32d5f6b`
