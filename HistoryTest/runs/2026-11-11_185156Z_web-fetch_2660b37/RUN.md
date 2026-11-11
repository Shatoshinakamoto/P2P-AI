# 2026-11-11_185156Z_web-fetch_2660b37 — Web runner behind the egress proxy in real Docker, proxy mode docs: 26 checks over the socket

- **Date (UTC) / duration:** 2026-11-11T18:51:56Z / 9.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (e2e test)
- **Machine:** cloud container

## What was tested and why

The web runner image (deploy/Dockerfile.web) on the internal network of deploy/compose.egress.yml, with the egress proxy in mode docs. The probe plays the gateway: it signs web_fetch commands with a throw-away key and sends them to the runner's socket. Checked: the runner reports that it has no route of its own; an allowed documentation page arrives as text with a title and absolute links; an http address on the same site follows its redirect to https; a host that is not on the list is refused by the proxy; 14 addresses (cloud metadata, router, loopback in three spellings, localhost, single-label and .local names, other ports, ftp, file, credentials, an over-long URL) are refused before the proxy is asked; a replayed command, a command signed with another key, for another gateway id, changed after signing, of another type, and an unsigned request are refused; the probe itself has no network.

## How it was run

docker compose -f deploy/compose.egress.yml -f cloud-ca.override.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check egress web web-check, then down -v. Docker 29.9.2, Compose v5.6.1, cloud container. IMPORTANT: this cloud environment re-terminates outbound TLS with its own certificate authority. The override file (kept in projects/input) mounts that authority's bundle into the web runner and sets SSL_CERT_FILE, so the runner can verify the certificates it is shown here. Certificate verification stays on. The run without the override is recorded separately.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 9.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

docker compose -f deploy/compose.egress.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check egress web web-check; docker compose -f deploy/compose.egress.yml --profile web down -v

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud-ca.override.yml`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_185156Z_web-fetch_2660b37`
