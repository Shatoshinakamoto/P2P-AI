# scripts/redis_modes_e2e.sh

Runs the Go gateway's shared replica state ([../features/gateway-shared-state.md](../features/gateway-shared-state.md))
against real Redis servers in all three `GATEWAY_REDIS_MODE` values. Added 2026-11-12 with Sentinel and Cluster support.

The unit tests use miniredis, which is neither a Sentinel nor a Cluster. This script starts throwaway local servers
and runs `go test -run RealRedis ./internal/gateway/` in `P2P-AI-Gateways/Go` (file `shared_sched_redis_test.go`)
with `P2P_TEST_REDIS_URL` and `P2P_TEST_REDIS_MODE` set for each:

| Mode | Servers | What it proves |
|---|---|---|
| `single` | one `redis-server` | the scripts on a real server (not miniredis' interpreter) |
| `sentinel` | a master, one replica, three Sentinels (quorum 2); then `SENTINEL FAILOVER` and the same tests again | the failover client finds the master through the Sentinels and follows a failover |
| `cluster` | three masters (`redis-cli --cluster create`, no replicas) | every multi-key Lua script and MULTI stays in one hash slot (the `{prefix}` hash tag); without the tag Redis answers CROSSSLOT |

The tests (9 per mode): memory reservations and their script, operator states, keys with usage and the monthly cap,
the shared rate limit, the node registry (register, heartbeat through the other replica, replace, self-delete), job
status and its owner check, per-key concurrency leases, and the key names of the mode. A skipped test counts as a
failure, so a run cannot pass without a server.

```
scripts/redis_modes_e2e.sh [--mode single|sentinel|cluster|all] [--keep]
```

| Flag | Default | Allowed | What it does | Security |
|---|---|---|---|---|
| `--mode MODE` | `all` | `single`, `sentinel`, `cluster`, `all` | Runs one mode or all three | none |
| `--keep` | off | flag | Leaves the servers running and prints the temp folder (PIDs in its `pids` file) | servers stay up on loopback without a password until you stop them |
| `-h`, `--help` | | flag | Prints the header | none |

**Needs:** `redis-server` and `redis-cli` 7 or newer (Sentinel is `redis-server --sentinel`), Go 1.26+. No root: the
servers use unprivileged ports. **Environment:** `BASE_PORT` (default `17300`); the script uses `BASE_PORT` to
`BASE_PORT+29` on 127.0.0.1. **Exit codes:** 0 all modes passed, 1 a test failed or the failover did not happen,
2 usage, 3 a missing tool or a server that did not start. **Output:** the `--- PASS`/`--- FAIL` lines of each run,
then `PASS <name>` or `FAIL <name>` per mode and `ALL PASS (<mode>)`.

## Security

* Every server binds 127.0.0.1 with protected mode on and no persistence (`--save ""`, `--appendonly no`). Data and
  Sentinel config files live in a `mktemp -d` folder that is removed on exit (CWE-377, CWE-459).
* Plaintext `redis://` is accepted by the gateway here only because every host is loopback (`validateRedis`,
  CWE-319). TLS is not exercised by this script; `shared_modes_test.go` checks the TLS settings of each mode
  (verification forced on, no fixed server name with several hosts).
* The tests write only under a random prefix (`p2ptest<16 hex>`, hash-tagged in cluster mode) and delete only those
  keys. No password or secret is used, and nothing leaves the host.

## Examples

```bash
scripts/redis_modes_e2e.sh                      # all three modes
scripts/redis_modes_e2e.sh --mode sentinel      # Sentinel with the forced failover only
BASE_PORT=18300 scripts/redis_modes_e2e.sh --mode cluster --keep   # other ports, keep the cluster for redis-cli
```

## Results

| Date | Machine | Redis | Result |
|---|---|---|---|
| 2026-11-12 | cloud | 7.0.15 | all modes pass: 9/9 single, 9/9 Sentinel, 9/9 after the failover, 9/9 Cluster. Negative control: without the hash tag, Cluster fails 8 of 9 with CROSSSLOT |

## Troubleshooting

| Symptom | Fix |
|---|---|
| `redis on port N did not start` | A port in the range is taken: set `BASE_PORT`. The server log is in the temp folder (`--keep`). |
| `FAIL sentinel: the failover did not happen` | The Sentinels had not seen the replica yet, or the machine is very slow. Run again with `--mode sentinel`. |
| `FAIL <mode>: tests were skipped` | `P2P_TEST_REDIS_URL` did not reach the tests; run the script from the checkout, not a copy. |
