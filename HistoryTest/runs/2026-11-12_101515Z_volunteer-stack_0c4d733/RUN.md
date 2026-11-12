# 2026-11-12_101515Z_volunteer-stack_0c4d733 — All-in-one volunteer stack end to end (own gateway, mock Ollama, Linux sandbox, web runner)

- **Date (UTC) / duration:** 2026-11-12T10:15:15Z / 89.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 0c4d7338b3da3a683b8439b0b9dabe87180825ba / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** cloud container

## What was tested and why

From nothing: setup.sh writes its files and starts gateway, node, Linux sandbox, web runner and egress proxy; every internal network has no host address; the three isolation probes report isolated; the HTTPS API lists the model, makes and deletes a key, answers a chat completion through the node and runs code jobs as UID 10002 with no network; a host canary shows a plain internal network reaching a host service (the gap) and the stack's three networks not reaching it; teardown leaves nothing.

## How it was run

Images are first rebuilt from this commit by projects/input/prebuild_cloud.sh: the cloud container's TLS-inspecting proxy breaks go build and pip in Docker builds, so two Dockerfiles get a BuildKit CA secret on one RUN line (the script prints and checks that this is the only difference). Then scripts/volunteer_stack_e2e.sh --replace --no-build. Docker Engine 29.9.2, Compose 5.6.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 2, skipped 0 (packages); exit code 1; duration 89.2 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `0c4d7338b3da` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_101515Z_volunteer-stack_0c4d733`
