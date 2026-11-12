# `deploy/volunteer/isolation_probe.py`

Checks from inside a container that its network reaches only what it should. Part of the all-in-one volunteer stack
([features/volunteer-all-in-one.md](../features/volunteer-all-in-one.md)). Added 2026-11-12.

## Synopsis

```
docker compose run --rm probe-backend      # in deploy/volunteer; also probe-gateway, probe-web, probe-relay (remote mode),
                                           # probe-windows and probe-windows-prep (setup.sh --windows)
python3 isolation_probe.py                 # inside any container (configuration from the environment)
```

`setup.sh` runs the three probe services after every start. Each one uses the `ollama-guard` image (Python standard
library only), mounts `isolation_probe.py` read-only and joins exactly one internal network. No privileges: it only
opens and closes TCP connections and reads `/proc/net/route`.

**Windows VM probes (2026-11-12, `setup.sh --windows`,
[features/volunteer-windows-vm.md](../features/volunteer-windows-vm.md)).** `probe-windows` joins `win_internal`
and must reach `windows:8006` (setup sets `P2P_PROBE_WINDOWS_PASS`), so only the VM container answers.
`probe-windows-prep` (profile `probe-windows-prep`) joins `win_prep` before the one-time download and must reach
`windows-egress:3128` and nothing else; if it fails, setup stops with exit 5 before anything is downloaded.

## What it checks

1. **Route:** no default route (an internal network has none).
2. **Bridge address:** each subnet's `.1` address (where Docker puts the host's side of a bridge) on the host ports
   below must not answer. If Docker's DNS names that address, it is a peer container (on a bridge without a host
   address the first container gets `.1`) and is recorded as `gateway_guess` / `peer_container` instead.
3. **Must fail:** the fixed targets below plus `PROBE_MUST_FAIL`.
4. **Must pass:** `PROBE_MUST_PASS`, so a broken network that reaches nothing does not count as isolated.
5. **DNS:** whether `example.com` resolves. A resolving name is a warning; it fails only with `PROBE_DNS_MUST_FAIL=1`.

### Fixed targets (always tried)

| Target | Why it is there | Added |
|---|---|---|
| `169.254.169.254:80` | cloud metadata service (credential theft, CWE-918) | 2026-11-12, design "All-in-one volunteer node" |
| `1.1.1.1:443`, `8.8.8.8:53` | public internet (no route out) | 2026-11-12 |
| `192.168.0.1:80`, `192.168.1.1:80`, `10.0.0.1:80` | common home routers | 2026-11-12 |
| `host.docker.internal` on 22, 80, 443, 445, 2375, 3389, 11434 | the host: SSH, web, SMB, Docker API, RDP, Ollama | 2026-11-12 |
| subnet `.1` on the same ports | the host's address on this bridge (the gap fixed with `inhibit_ipv4`) | 2026-11-12 |

All were requested by Pheonix's isolation requirement (2026-11-12: containers "not escape and access lan unless they
are allowing access to host ollama"). Change the list only in a reviewed pull request; removing a target weakens the
check. `PROBE_MUST_FAIL` adds the host's own router and LAN address, which setup finds from the routing table.

## Environment

| Variable | Type | Default | Allowed | Description |
|---|---|---|---|---|
| `PROBE_NAME` | string | `probe` | `[a-z0-9_-]{1,32}` | label in the output |
| `PROBE_MUST_FAIL` | list | empty | `host:port`, comma-separated, at most 64 | extra targets that must not answer |
| `PROBE_MUST_PASS` | list | empty | same | targets that must answer |
| `PROBE_TIMEOUT_S` | integer | `2` | 1-10 | connect timeout |
| `PROBE_DNS_MUST_FAIL` | `0`/`1` | `0` | `0`, `1` | fail when a public name resolves |

Invalid values exit 2 without echoing the input (CWE-20, CWE-117).

## Output and exit codes

One JSON object per check, then a summary:

```
{"probe": "backend", "check": "route", "target": "default", "expect": "absent", "ok": true, "detail": "absent"}
{"probe": "backend", "check": "gateway_guess", "target": "172.18.0.1", "expect": "host_or_peer", "ok": true, "detail": "peer_container"}
{"probe": "backend", "check": "tcp", "target": "169.254.169.254:80", "expect": "unreachable", "ok": true, "detail": "ENETUNREACH"}
{"probe": "backend", "check": "tcp", "target": "ollama:11434", "expect": "reachable", "ok": true, "detail": "connected"}
{"probe": "backend", "summary": true, "checks": 17, "failed": 0, "verdict": "isolated"}
```

Exit 0 = `isolated`, 1 = `NOT_ISOLATED` (a line with `"ok": false` says which address answered), 2 = bad configuration.

## Examples

```bash
cd deploy/volunteer
docker compose run --rm probe-backend
docker compose run --rm -e PROBE_MUST_FAIL=192.0.2.10:22 probe-web      # add a target for one run
docker compose run --rm -e PROBE_DNS_MUST_FAIL=1 probe-gateway          # strict DNS
docker compose --profile windows-prepare up -d --wait windows-egress && docker compose run --rm probe-windows-prep
```

Tests: `python3 -m unittest scripts/test_isolation_probe.py` (loopback only, a fake routing table).
