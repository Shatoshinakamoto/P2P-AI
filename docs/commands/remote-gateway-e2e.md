# scripts/remote_gateway_e2e.py

End-to-end check of the all-in-one volunteer stack in **remote mode**: the node works for a gateway on another
machine and reaches it only through the gateway relay ([../features/egress-proxy.md](../features/egress-proxy.md),
mode `gateway`; [../configuration/volunteer-compose.md](../configuration/volunteer-compose.md),
`compose.remote-gateway.yml`). Added 2026-11-12 for the PC batch: the comparison runs
([volunteer-compare.md](volunteer-compare.md), layout B) tested the relay on a Linux Docker bridge address, which
Docker Desktop does not route to the host; this script runs the same idea with the gateway on the host's own LAN
address, so it works on Windows (Docker Desktop and Git Bash) as well as on Linux.

What it does, in order:

1. Builds the Go gateway (`P2P-AI-Gateways/Go/cmd/gateway`) and the certificate tool (`deploy/ingress gencert`) from
   the checkout into a private temporary folder.
2. Makes a test CA and a one-day server certificate for `127.0.0.1` and the LAN address, then deletes the CA key.
3. Starts the gateway natively: admin API on `127.0.0.1:<random>`, node port (HTTPS) on `<lan-ip>:<random>` only,
   `GATEWAY_NODE_REQUIRE_APPROVAL=true`, a 20 s heartbeat timeout, keys and token from the OS CSPRNG.
4. Checks that `setup.sh` refuses, with exit 2 and before writing any file: the private URL without
   `--gateway-on-lan`, a loopback URL (`https://127.0.0.1:...`), and plain `http://`.
5. Runs `deploy/volunteer/setup.sh --force --mock-ollama --linux off --gateway-url https://<lan-ip>:<port>
   --gateway-on-lan` with the token file, the public key file, the CA file and the leaf pin. setup must exit 0 and
   report `internal networks have no host address`, `probe-backend: isolated` and `probe-relay: isolated`.
6. Waits for the node to attach, checks it waits for approval, approves it with the admin key, waits until
   `GET /v1/models` lists `mock-model:1b`, and sends one chat with a throw-away user key (deleted afterwards).
7. Stops the node container so its tunnel closes, then reads the relay's log: there must be a line
   `egress kind=relay target=<lan-ip>:<port> outcome=ok` with bytes in both directions, and no other target opened.
   The node must go offline at the gateway, and after `docker compose start p2p-node` come back through the relay,
   still approved.
8. From `p2p-volunteer_relay_internal` (where the node sits), asks the relay for CONNECT tunnels: the gateway's node
   port must open (200); the admin port, the host's ports 22 and 445, loopback, cloud metadata (169.254.169.254),
   1.1.1.1 and example.org must be refused (403).
9. Stops the stack (`docker compose down --remove-orphans`, volumes kept), removes the `.env`, `secrets/` and
   `gateway/` it wrote in `deploy/volunteer`, stops the gateway and deletes the work folder.

## Synopsis

```
python3 scripts/remote_gateway_e2e.py --replace [--lan-ip IP] [--no-build] [--linux off|base] [--bash FILE]
                                      [--setup-timeout S] [--out DIR] [--keep] [--via-reach]
```

| Flag | Default | Allowed | What it does | Security |
|---|---|---|---|---|
| `--replace` | off | | **Required.** Lets the test run `setup.sh --force`, which stops a running `p2p-volunteer` stack and replaces `deploy/volunteer/.env`, `secrets/` and `gateway/`. | Test machines only: a real volunteer setup in that folder is replaced. Volumes (a downloaded model) stay. |
| `--lan-ip` | the default route's source address | an IPv4 address in 10/8, 172.16/12, 192.168/16 or 100.64/10 | The address the test gateway's node port listens on, and the `--gateway-url` host. | The gateway is never put on a public address or on every interface (`0.0.0.0`). Other machines on the LAN can reach the port during the test; it is TLS with a random token, approval on, and lives only for the run. |
| `--no-build` | off | | Passes `--no-build` to `setup.sh`: use images that already exist. | Make sure the images are from this checkout (`p2p-ai/egress:dev` needs mode `gateway`). |
| `--linux` | `off` | `off`, `base` | `setup.sh --linux`. `off` skips the sandbox (faster); `base` adds it. | none |
| `--bash` | Git Bash on Windows, else `bash` on PATH | a file | The bash that runs `setup.sh`. | On Windows `C:\Windows\System32\bash.exe` (the WSL launcher) is refused: it would run setup in WSL with another Docker. |
| `--setup-timeout` | 2400 | 60-7200 | Seconds for the `setup.sh` run (image builds). | none |
| `--out` | none | a folder | Writes `setup.log`, `gateway.log`, `relay.log`, `p2p-node.log`, `gateway-relay.log`, `relay-probe.jsonl` and `summary.json`, all redacted. | The LAN address becomes `<lan-ip>`, the work folder `<work>`, the checkout `<repo>`, the home folder `~` (also in its Git Bash form), and every key and token `<redacted>` (CWE-532, CWE-200). |
| `--keep` | off | | Leaves the stack running and keeps the work folder (its throw-away keys and the gateway log). The gateway itself stops when the script ends. | Delete the work folder when done; run `docker compose down` in `deploy/volunteer`. |
| `--via-reach` | off | | (2026-11-17, ADR-026) The node finds the gateway by its relay name `<id>.reach.p2p-ai.invalid` through a reach relay, as for a gateway behind NAT with no port forwarded. The script builds `p2preach`, makes the reach key with `p2preach keygen`, adds the relay name to the gateway's test certificate, runs a throw-away `p2preach relay` (name `relay.test`, its own one-day CA) and the gateway agent `p2preach serve --connect` on the LAN address, checks that setup refuses a relay name without `--gateway-relays` and with `--gateway-on-lan`, runs `setup.sh --gateway-url https://<relay name>:8090 --gateway-relays https://relay.test:<port> --no-start`, and starts the stack with the test-only overlay `compose.zz-reach-test.yml` (trusts the test relay's CA, resolves `relay.test` to the LAN address; removed afterwards). The same join, approval, chat, restart and target checks follow, plus the relay's and the agent's logs. `--out` adds `reach-relay.log`, `reach-agent.log` and `compose-up.log`. | The node's TLS, CA, pin and token run end to end inside the relay hop, which is TLS too (CWE-295, CWE-319). The reach key is made with mode 0600 in the private work folder and never printed (NIST SC-12). setup.sh's own isolation probes do not run in this mode (the stack is started by the script); the target probe still does. A real relay has a public name and certificate, so a deployment needs neither overlay setting. |
| | | | Since 2026-11-17 (phase 3b) `--via-reach` also runs a throw-away `p2preach rendezvous` next to the relay: the agent registers there too, setup.sh gets `--gateway-rendezvous` (and must refuse it without `--gateway-relays`), and `P2P_RELAY_REACH_RENDEZVOUS` must hold it |
| `-h`, `--help` | | | Usage. | none |

Exit codes: 0 every check passed, 1 a check failed, 2 a setup error (missing tool, no private LAN address, a build
or the gateway start failed, `--replace` missing).

Needs: Python 3.9+, the Go toolchain (the repository pins Go 1.27.4), Docker with Compose 2.24+, bash (Git Bash on
Windows). No root. It prints a note when other Compose projects run (the PC rule is one Docker test at a time).

Environment variables read: `PATH`, `ProgramFiles` (Windows, to find Git Bash), `P2P_OLLAMA_GUARD_IMAGE` (the probe
image, default `p2p-ai/ollama-guard:dev`). The gateway and the certificate tool get an environment built from scratch
(`selftrain_e2e.child_env`); `go build`, `setup.sh` and `docker` get the caller's environment, because they need its
Go and Docker settings.

## Examples

Linux or Windows (Git Bash or PowerShell), images built by setup:

```
python3 scripts/remote_gateway_e2e.py --replace --out D:/p2p-ai-ci/results/remote-gw
```

With images already built, a chosen LAN address and the sandbox on:

```
python3 scripts/remote_gateway_e2e.py --replace --no-build --lan-ip 192.168.1.20 --linux base
```

Cloud (Linux Docker Engine with no RFC 1918 interface address): the Docker bridge address stands in for the LAN
address, and `--no-build` because the cloud's intercepting proxy breaks `pip` inside image builds:

```
python3 scripts/remote_gateway_e2e.py --replace --no-build --lan-ip "$(docker network inspect bridge --format '{{(index .IPAM.Config 0).Gateway}}')"
```

## Output

One `PASS:` or `FAIL:` line per check, the relay probe's answers (`relay CONNECT <target> -> <status> (want ...)`) and
a summary line `remote-gateway-e2e: N passed, M failed`. The LAN address is printed as `<lan-ip>`.

## Security

- The gateway's admin API listens on 127.0.0.1 only; the node port on one private address only, with TLS (TLS 1.2+),
  a one-day certificate from a CA whose key is deleted at once, a random enrollment token and approval of new nodes
  (NIST SC-7, SC-8, AC-3; CWE-295, CWE-319).
- Keys and tokens come from `secrets.token_urlsafe(32)`; they reach the gateway as environment variables and
  `setup.sh` as files in the 0700 work folder, never on a command line or in output (CWE-214, CWE-532).
- Every command is an argument list, never a shell string (CWE-78). The relay probe's program goes to the container on
  stdin; the probe container has no capabilities, a read-only root and `no-new-privileges`.
- The stack is checked from the inside: setup's own probes, the relay's log, and a CONNECT probe that must be refused
  for everything but the gateway's node port (NIST SC-7, AC-4; CWE-918, CWE-441).
- On Windows the first run may show a Windows Defender Firewall prompt for `gateway.exe`. The test does not need an
  inbound rule (the relay's connection comes from Docker Desktop on the same PC), so cancelling the prompt is the safe
  answer; if the node then never attaches, record that as a finding rather than opening the firewall.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `no private LAN address found` | The default route's address is not private (cloud, VPN). Pass `--lan-ip` with a private address of this host (on Linux Docker Engine the Docker bridge address works). |
| `bash is required` on Windows | Install Git for Windows or pass `--bash "C:/Program Files/Git/bin/bash.exe"`. |
| `setup.sh --gateway-url ... (exit 4)` | A Docker step failed: the log tail is printed; with `--out` see `setup.log`. In the cloud, use `--no-build`. |
| The node never attaches | The relay could not reach `<lan-ip>:<port>`: a host firewall, or (Docker Desktop) a LAN address the VM cannot reach. See `gateway-relay.log` for `outcome=` lines. |
| `relay log: ... outcome=ok` fails | The node's tunnel did not close within 30 s of the stop; see `relay.log`. |

## Test evidence

- [HistoryTest/runs/2026-11-17_051849Z_reach_2441246](../../HistoryTest/runs/2026-11-17_051849Z_reach_2441246/RUN.md): Windows PC, Docker Desktop, `--via-reach`: 21 of 21
  checks pass (a full node join to a gateway behind NAT through a relay).

- [HistoryTest/runs/2026-11-12_133429Z_remote-gateway_3ee98e6](../../HistoryTest/runs/2026-11-12_133429Z_remote-gateway_3ee98e6/RUN.md):
  cloud, Linux Docker Engine, bridge address as the LAN address, `--no-build`: 19 of 19 checks pass.
- Unit tests of the helpers: `python3 -m unittest scripts/test_remote_gateway_e2e.py` (address filter, redaction,
  pin, bash lookup).
