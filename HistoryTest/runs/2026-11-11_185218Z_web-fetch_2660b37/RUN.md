# 2026-11-11_185218Z_web-fetch_2660b37 — Web runner behind the egress proxy in real Docker, proxy mode open: 26 checks, a public name with a private address is r

- **Date (UTC) / duration:** 2026-11-11T18:52:18Z / 9.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (e2e test)
- **Machine:** cloud container

## What was tested and why

The same stack and probe as the mode docs run, with the egress proxy in mode open (every public host). Extra check: https://192.168.1.1.nip.io/ is a public DNS name that resolves to a private address; the runner lets the name through (it looks public) and the proxy must refuse it after resolving it (private_address). The unlisted-host check does not apply in mode open.

## How it was run

P2P_EGRESS_MODE=open P2P_WEB_PROBE_PRIVATE_URL=https://192.168.1.1.nip.io/ docker compose -f deploy/compose.egress.yml -f cloud-ca.override.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check egress web web-check, then down -v. Docker 29.9.2, Compose v5.6.1, cloud container. As in the mode docs run, the override (projects/input) makes the runner trust the certificate authority with which this cloud environment re-terminates outbound TLS; certificate verification stays on.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 9.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

P2P_EGRESS_MODE=open P2P_WEB_PROBE_PRIVATE_URL=https://192.168.1.1.nip.io/ docker compose -f deploy/compose.egress.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check egress web web-check; docker compose -f deploy/compose.egress.yml --profile web down -v

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud-ca.override.yml`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_185218Z_web-fetch_2660b37`
