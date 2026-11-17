# `deploy/compose.punch-python.yml` (Python node dialer, test overlay)

## What it is
A TEST ONLY Compose overlay on [deploy/compose.punch-test.yml](compose-punch-test.md), for
`scripts/punch_nat_e2e.py --scenario python-cone|python-symmetric|python|all`
([commands/punch-nat-e2e.md](../commands/punch-nat-e2e.md)). It replaces `agent-b`, the dialer behind NAT B, with the
Python node's own dialer (`p2pnode/reach.py` and `reach_quic.py`, ADR-026 phase 2b,
[features/python-node-reach.md](../features/python-node-reach.md)). The relay and the gateway agent behind NAT A stay
the real Go `p2preach`, so a pass proves interop through two real NATs. **Never deploy it.**

* **Location:** `deploy/compose.punch-python.yml`; image `p2p-ai/punch-python:dev` from `deploy/Dockerfile.punch-python`.
* **Format:** Compose Specification YAML, merged over the base file.
* **Load order:** last: `-f deploy/compose.punch-test.yml -f deploy/compose.punch-python.yml`.
* **Reload:** the runner brings the project down with its volumes before and after the scenario.
* **Inputs:** `PUNCH_TEST_ID` (the gateway id `keygen` printed), set by the runner; for `python-symmetric` the runner
  also sets `PUNCH_TEST_NAT_B_FLAGS=--random-fully` on the base file.
* **Secrets:** none. The relay CA is the base file's throw-away one.

## Keys
| Key | Value | Security impact |
|---|---|---|
| `services.agent-b.image` | `p2p-ai/punch-python:dev` | Built from this checkout; base `python:3.13-slim` pinned by digest; only `deploy/requirements/node-punch.txt` installed with `--require-hashes --only-binary=:all:` (CWE-494) |
| `services.agent-b.build` | context `..`, `deploy/Dockerfile.punch-python` | The image copies only `p2pnode/` and `tests/reach_dial_cli.py` |
| `services.agent-b.command` | `--relay https://relay.test:8443/ --to <id>.reach.p2p-ai.invalid:8090 --listen-port 18090 --ca /t/relay.pem` | The same meaning as `p2preach dial`'s flags; `reach_dial_cli.py` checks them with the node's own `reach.validate`, so the test cannot use looser rules |

Everything else comes from the base file's `agent-b`: non-root UID 10008, `cap_drop: [ALL]`, read-only root,
`no-new-privileges`, 128 MiB and 64 pids (CIS Docker 5.3, 5.12, 5.25), the network namespace of `netns-b` and the
read-only `punch_tls` volume.

## Example
```bash
python3 scripts/punch_nat_e2e.py --scenario python --out /tmp/punch-python
```

## Risks
* `reach_dial_cli.py` listens on a fixed loopback port; the node itself uses a random one. It is a test tool only.
* The overlay changes only `agent-b`; if the base file's `agent-b` loses its hardening, so does this one.
