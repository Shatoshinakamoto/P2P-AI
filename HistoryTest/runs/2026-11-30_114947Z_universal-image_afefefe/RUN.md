# 2026-11-30_114947Z_universal-image_afefefe — Universal sandbox image built on the PC and its tools checked

- **Date (UTC) / duration:** 2026-11-30T11:49:47Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** afefefe3 / main (PR 637)
- **Area / components under test:** universal-image (build test)
- **Machine:** user PC (Windows)

## What was tested and why

docker build of deploy/Dockerfile.sandbox.universal-lite-debian12 from a fresh clone of main, then a smoke run of the image with no network, a read-only root, no capabilities and no-new-privileges.

## How it was run

PowerShell script build.ps1 (projects/input), run hidden: git clone --depth 1 main, docker build --progress=plain, docker run --network none ... sh -c 'tool versions; git config --system --list; probe-platform.sh'.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build exit 0 (Docker 29.9.2, about 5 minutes with cached base layers); image sha256:7db8db86d8f9fdcf39273299f7696368daace2e2928f8de741292e85af4e3a8a, 4.42 GB. Runs as uid 10002 gid 10001, P2P_SANDBOX_COPY_KIND=universal. gopls v0.24.0, osv-scanner 2.7.1, pyright 1.1.414, typescript-language-server 5.3.0, tsc 5.9.3, go 1.27.4, Python 3.13.18, Node 22.23.5. git system settings as designed (hooksPath /dev/null, fsmonitor false, protocol.allow never, file always, safe.directory /work/*). The probe lists the new tools in the python, javascript and go toolchains.

passed 1, failed 0, skipped not counted.

## Failures and analysis

gitleaks works but 'gitleaks version' printed its placeholder text, because the version is a link-time variable; fixed in the next commit by passing -ldflags -X ...version.Version=v8.30.1 (checked in the cloud: prints v8.30.1); the PC rebuild follows.

## Verdict: pass

The cloud has no Docker daemon; first real build of the U2b image.

## How to reproduce

Check out commit `afefefe3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/build.log`: log of the run
- `logs/smoke.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/build.ps1`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_114947Z_universal-image_afefefe`
