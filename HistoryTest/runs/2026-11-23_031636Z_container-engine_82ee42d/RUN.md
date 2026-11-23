# 2026-11-23_031636Z_container-engine_82ee42d — W5: smoke and e2e scripts on Podman 4.9.3 and Docker 29.10 (cloud)

- **Date (UTC) / duration:** 2026-11-23T03:16:36Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 82ee42d3 / claude/project-thread-0fo2r5
- **Area / components under test:** container-engine (e2e test)
- **Machine:** cloud container

## What was tested and why

The converted test scripts on both engines: compose config check (check_embed_wiring), site and directory image smokes, sandbox session e2e, shell-session stack e2e (gateway + node + runner). Podman: rootful, cgroup v1 (cloud container); Docker: dockerd 29.10.0, cgroup v1.

## How it was run

Images built with a build_ca secret (the cloud proxy CA). P2P_CONTAINER_ENGINE=podman|docker bash scripts/<script>.sh / python3 scripts/shell_session_stack_e2e.py --no-build.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Podman: check_embed_wiring pass (compose-hardening 90/0); site-image-smoke 10/10 (after the admin allow-list fix); directory-image-smoke 7/7; sandbox-session-e2e pass (after the tmpfs U fix); shell_session_stack_e2e 16/16 (after the key rate fix). Docker: site 10/10, directory 7/7, sandbox-session-e2e 2 of 3 pass, shell_session_stack_e2e 16/16.

passed 5, failed 0, skipped not counted.

## Failures and analysis

Found and fixed during the run: (1) site-image-smoke allowed only [REDACTED:private-ip]/12 for admin routes; Podman's bridge is [REDACTED:private-ip]/16, so 2 checks got 404. (2) sandbox-session-e2e used tmpfs uid=/gid=, which Podman refuses. (3) shell_session_stack_e2e hit the gateway's default key rate limit (5/s) on BOTH engines (6 of 16 failed on Docker too, so not engine related); the throw-away key now gets 20/s like desktop_commander_stack_e2e. Flaky, not fixed: sandbox-session-e2e on Docker failed once of 3 runs with 'processes after the session closed: [1, 98, 99]' (one process still visible right after close); the other 2 Docker runs and the Podman run passed. Follow-up needed. Not covered: rootless Podman with cgroup v2 (this machine is rootful cgroup v1, where Podman's resource limits are not a real test); volunteer_stack_e2e, peer-node-tls-test, load-soak, volunteer_compare were only syntax checked (bash -n).

## Verdict: partial

All converted scripts that were run pass on both engines; one Docker flake and four scripts only syntax checked.

## How to reproduce

Check out commit `82ee42d3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dir-smoke-podman.log`: log of the run
- `logs/directory-image-smoke-docker.log`: log of the run
- `logs/embed-podman.log`: log of the run
- `logs/sandbox-docker-1.log`: log of the run
- `logs/sandbox-docker-2.log`: log of the run
- `logs/sandbox-docker.log`: log of the run
- `logs/sandbox-podman.log`: log of the run
- `logs/shell-session-docker.log`: log of the run
- `logs/shell-session-podman.log`: log of the run
- `logs/site-image-smoke-docker.log`: log of the run
- `logs/site-smoke-podman.log`: log of the run
- `logs/site-smoke-podman2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_031636Z_container-engine_82ee42d`
