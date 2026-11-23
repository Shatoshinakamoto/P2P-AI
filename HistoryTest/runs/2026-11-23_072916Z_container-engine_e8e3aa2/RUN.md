# 2026-11-23_072916Z_container-engine_e8e3aa2 — W4 fix: Dockerfiles with the apt-installer stage build on Docker 29.10 and Podman 4.9.3

- **Date (UTC) / duration:** 2026-11-23T07:29:16Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** e8e3aa29 / #625
- **Area / components under test:** container-engine (build test)
- **Machine:** cloud container

## What was tested and why

The new RUN --mount=type=bind,from=apt-installer form on both engines: deploy/Dockerfile.sandbox and deploy/Dockerfile.node.python, --no-cache; plus scripts/check-dockerfile-pins.py (39 Dockerfiles, 0 violations) and its unit tests (13 passed).

## How it was run

docker|podman build --no-cache --secret id=build_ca,src=<proxy CA> -f deploy/Dockerfile.<x> .

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

sandbox: Docker pass, Podman pass. node.python: Podman pass; Docker: the apt step with the stage mount passed (87 packages, 3.6 s), then pip failed with CERTIFICATE_VERIFY_FAILED against pypi through this cloud machine's TLS proxy (the Docker build gives pip no proxy CA; environment, not this change).

passed 3, failed 0, skipped not counted.

## Failures and analysis

Not a test of SELinux: this cloud Podman does not enforce SELinux, so the PC re-run on the Hyper-V machine is still needed.

## Verdict: partial

The changed step passes on both engines; one Docker build stopped later at an unrelated proxy-CA problem; SELinux path not covered here.

## How to reproduce

Check out commit `e8e3aa29` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/build-docker-node.python.log`: log of the run
- `logs/build-docker-sandbox.log`: log of the run
- `logs/build-podman-node.python.log`: log of the run
- `logs/build-podman-sandbox.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_072916Z_container-engine_e8e3aa2`
