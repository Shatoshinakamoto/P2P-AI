# Local test run of the master gateway (`master/local/master_local.py`)

Status: built 2026-11-21. Pheonix asked for local runs first ("replace with the actual domain connection later on
after getting its layout ready and tested using local test runs"); the live domain run comes later on another machine.

## 1. Overview

One command starts the whole master layout on loopback and checks that it behaves as ADR-032 says. It needs no
domain, no Cloudflare and no Docker, so it runs on a laptop, a PC or in the cloud.

## 2. How it works

| Process | What it is | Settings that matter |
|---|---|---|
| `stuns` | `p2preach stuns` (P2P-AI-Stuns, public p2preach 0.4.0): responder plus its own signed sign-up | `--listen 127.0.0.1:<port>`, `--registry` = the registry, `--allow-http` (INSECURE — DEV ONLY, loopback registry) |
| `registry` | `master/registry` | online key + root-signed certificate, `REGISTRY_STUNS_KEYS`, `REGISTRY_ALLOW_PRIVATE=1` (dev only) |
| `hub` | public Go `federation-hub`: the master root hub | `GATEWAY_FEDERATION_HUB_OPEN=true`, TLS from the run's test CA, `GATEWAY_EXEC=off`, `GATEWAY_P2P_ONLY=true` |
| `gw-a` | volunteer gateway, sharing on | `GATEWAY_MASTER=on`, `GATEWAY_MASTER_URL`/`_HUB_KEYS` = the hub, member key file, `GATEWAY_FEDERATION_CA_FILE` = test CA |
| `node-a1`, `node-a2` | Python nodes on A | A1 `serve_master: true`, A2 `serve_master: false` |
| `gw-b` | volunteer gateway, opted out | `GATEWAY_MASTER=off` (master address and key still set, to prove off wins) |
| `gw-c` | volunteer gateway, sharing on but dormant | no member key file |
| `mock-ollama` | P2P-AI's test-only mock model | `mock-model:1b` |

The checks, in order (each prints PASS or FAIL):

1. The registry refuses a Stuns server that does not answer STUN (422), and `p2preach stuns` registers itself, passes the probe and is listed.
2. `/v1/stuns` verifies under the pinned root key and lists exactly that server; a tampered copy (bad_sig) and any
   other root key (bad_cert) are refused.
3. Nodes A2 and B1 come online.
4. Gateway A's member link to the master connects; the master has exactly one member, approved by open joining at
   trust `public`; A's log says it is joining.
5. Gateways B and C have no member link (`/v1/admin/federation` 404) and their logs say "sharing off" and "dormant".
6. Master work with only A2 is not served (503) and A2 runs nothing; A's own key is still served by A2 (owner first).
7. With A1 online, master work is answered, and four more requests all run on A1 and none on A2.
8. At the end the master still has one member and its log has no trace of B or C.

## 3. How it is secure

* Loopback only, ephemeral ports; every key, token and the test CA are made per run (CSPRNG, P-256 test CA with
  2-day certificates) in a 0700 temp folder that is deleted at the end unless `--keep` (NIST SC-12, CWE-532).
* TLS between member and master is verified against the run's CA; nothing turns verification off (NIST SC-8).
* Children get an environment built from scratch, argument lists only, never a shell (CWE-526, CWE-78).
* `REGISTRY_ALLOW_PRIVATE=1` is **INSECURE, DEV ONLY** and used only because every address is loopback.
* When the run itself is root (a throwaway CI container), `p2preach` gets its test-only root override
  (`P2P_REACH_TEST_ALLOW_ROOT=1`, SECURITY-WARNING in the script); on a normal machine run it as your own user.

### Compose mode (`--compose`)

The same checks against the containers of `deploy/compose.yml` ([master-deploy.md](master-deploy.md)): the hub,
registry and Stuns server are the Compose services, and the script starts only the three test gateways, their nodes
and the mock model natively. Step 1 then checks that the Stuns **container** registered itself and is in the signed
list (the dead-server refusal is covered by the native mode and the unit tests), and one more check confirms the
master hub's own sharing switch is off. Run it on a fresh stack (`down -v` first), because members are kept in the
hub's volume.

## 4. How to use it

Needs Go, Node.js 20+ with npm, Python 3.10+ and openssl on PATH (and Docker with Compose v2.24+ for `--compose`), and a P2P-AI checkout with ADR-032 phase 2
(PR #604 branch or later) next to this repository.

```bash
python3 master/local/master_local.py                         # uses ../P2P-AI
python3 master/local/master_local.py --p2p-ai /path/to/P2P-AI --keep   # keep logs and configs, prints the folder
```

Compose mode, after `deploy/master-init.sh --p2p-ai ../P2P-AI --local-test` and
`docker compose -f deploy/compose.yml -f deploy/compose.local.yml --profile stuns up -d --build`:

```bash
python3 master/local/master_local.py --compose --p2p-ai ../P2P-AI
```

Exit codes: 0 every check passed, 1 a check failed, 2 setup error (missing tool, build failure, a process did not
start). With `--keep`, each process's log is `<name>.log` in the printed folder.

## 5. Dependencies

No new package. It builds the public Go gateway, federation hub and `p2preach` from the checkout, the registry from
its lockfile, and uses P2P-AI's test helpers (`scripts/selftrain_e2e.py`, `deploy/mock_ollama.py`), which are
test-only code.

## 6. Limitations and known risks

* No Cloudflare, tunnel or real domain: the live run (phase 6) checks the parts this cannot: Cloudflare's idle
  timeouts on the member link, DNS-only Stuns records and UDP through real NATs.
* Python nodes only; the other four nodes have the same `serve_master` unit tests in P2P-AI.
* The member-to-hub capacity report comes every few seconds, so step 7 waits up to 90 s for the first answer.

## 7. Troubleshooting

* `--p2p-ai must be a P2P-AI checkout with ADR-032 phase 2`: point `--p2p-ai` at a checkout that has
  `P2P-AI-Gateways/Go/internal/gateway/master.go`.
* `sync_protocol: ... does not have commit`: `git -C ../P2P-AI fetch origin main`.
* A step times out: run with `--keep` and read `hub.log`, `gw-a.log` and the node logs.

## 8. Test evidence

* 2026-11-21, cloud: [HistoryTest/runs/2026-11-21_153224Z_master-local_eb8fab4](../HistoryTest/runs/2026-11-21_153224Z_master-local_eb8fab4/RUN.md): npm audit 0 vulnerabilities, registry tests 20/20, local run 18 passed, 0 failed.
  Two earlier tries in the same session found test-script mistakes (`p2preach` refuses root; node names carry a
  peer-id suffix; the owner's key needs trusted nodes; the hub needs a capacity report first) and are described in
  that run's notes.
* 2026-11-21, cloud, with the public `p2preach stuns` (P2P-AI phase 4): [HistoryTest/runs/2026-11-21_182317Z_master-stuns_cfb30ed](../HistoryTest/runs/2026-11-21_182317Z_master-stuns_cfb30ed/RUN.md): native 18/18, Compose 17/17.
