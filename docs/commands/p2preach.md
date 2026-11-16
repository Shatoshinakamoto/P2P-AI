# `p2preach`: the connectivity agent

Status: **0.1.0, phase 0 of ADR-026** (2026-11-16). This version has the NAT check and the STUN responder. The
`dial` and `serve` modes (relay, rendezvous, hole punching) come in phases 1 and 2. Design:
[features/nat-traversal-design.md](../features/nat-traversal-design.md). Code: `P2P-AI-Nodes/Go/cmd/p2preach/`
and `P2P-AI-Nodes/Go/internal/reach/`.

## Synopsis

```
p2preach natcheck [--stun host:port,...] [--use-public-stun] [--ip both|4|6] [--port N] [--bind ADDR]
                  [--timeout 5s] [--allow-private-stun] [--json]
p2preach stun-serve [--listen :3478] [--per-source 10] [--global 2000]
p2preach version
```

**Privileges:** an ordinary user. The agent refuses to run as root (exit 2) because it needs no privilege: it uses
ports above 1024 and ordinary UDP sockets, never raw sockets (CWE-250, NIST AC-6).

## `natcheck`: can others reach me?

The command sends STUN Binding requests (RFC 8489) from one UDP socket per IP family to every server. It then compares
the public address and port that each server saw.

| Result | Meaning | What the agent will do (phases 1 and 2) |
|---|---|---|
| `open` | The mapped address is one of this host's own addresses, so there is no address translation (typical for IPv6). A firewall may still drop unsolicited packets | Hole punching, which also opens stateful firewalls |
| `cone` | Every server saw the same address and port (endpoint-independent NAT) | Hole punching should work |
| `symmetric` | Servers saw different ports or addresses | Use the relay |
| `unknown` | Only one server answered | Add a second server to tell cone from symmetric |
| `no_udp` | No server answered: UDP is blocked or the servers are down | Use the relay (TCP) |

| Flag | Type | Default | Allowed | Effect and security |
|---|---|---|---|---|
| `--stun` | list | `$P2P_REACH_STUN_SERVERS` | 1 to 8 `host:port` entries (IPv6 in brackets), separated by commas or spaces | The servers to ask. Normally your hub's or rendezvous's own responder (`stun-serve`). A host name must resolve to a public address unless `--allow-private-stun` is given (CWE-918) |
| `--use-public-stun` | bool | off | | Also asks `stun.l.google.com:19302`, `stun1.l.google.com:19302` and `stun.cloudflare.com:3478`. **Those operators see this host's public address** (decision Q2: off by default) |
| `--ip` | string | `both` | `both`, `4`, `6` | Which IP families to check. With `both` the two checks run at the same time. A family the host lacks reports `no_udp` |
| `--port` | int | `0` (any) | 0 to 65535 | The local UDP port. Set it to the port that peers would punch towards |
| `--bind` | IP | all addresses | an IP literal | The local address (tests use `127.0.0.1`) |
| `--timeout` | duration | `5s` | `1s` to `30s` | Overall time limit. Each server gets 3 tries, 0.5 s, 1 s and 2 s apart |
| `--allow-private-stun` | bool | off | | Allows STUN servers on private and loopback addresses (a LAN responder, tests). Link-local, multicast and unspecified addresses stay refused |
| `--json` | bool | off | | Prints `{"ipv4": Report, "ipv6": Report}`, which the desktop app reads |

The report gives the NAT type, the local socket, the mapped (public) address, and each server's answer with its round
trip, or the reason it gave no answer (`no answer`, `address not allowed`, `name lookup failed`, `no IPv6 address`).

**Privacy:** the public address is personal data. It is printed only to the operator's own terminal and never logged.
Redact it before sharing output (CWE-359, CWE-532).

## `stun-serve`: a STUN responder

This is the responder that hubs and rendezvous services run, so agents can check their NAT without a third party
(decision Q2).

| Flag | Type | Default | Allowed | Effect and security |
|---|---|---|---|---|
| `--listen` | UDP address | `:3478` | `host:port` | Where to answer. 3478 is the standard STUN port and needs no privilege |
| `--per-source` | int | `10` | 1 to 1000 | Answers per second for each source /24 (IPv4) or /56 (IPv6), so changing ports or the last address bits does not escape the limit (CWE-770) |
| `--global` | int | `2000` | 1 to 100000 | Total answers per second (NIST SC-5) |

The responder answers only an exact 20-byte Binding request with no attributes. Each answer is 32 bytes (IPv4) or 44
bytes (IPv6), so a spoofed request gains at most 2.2 times its size, within the rate limits (CWE-406). Everything
else is dropped without a reply. It logs counts when it stops (answered, dropped, rate-limited), never addresses.

## Environment, exit codes, output

| Variable | Used by | Meaning |
|---|---|---|
| `P2P_REACH_STUN_SERVERS` | `natcheck` | Server list when `--stun` is not given |
| `P2P_REACH_TEST_ALLOW_ROOT` | tests only | `1` lets the test binary run as root in a CI container. Never set it in a deployment |

Exit codes: `0` success (for `natcheck`, the check ran, whatever the NAT type); `1` runtime failure (no socket, or the
listener failed); `2` invalid arguments, no STUN server given, or running as root.

## Examples

```
# Basic: ask your hub's responder (two addresses, so cone and symmetric can be told apart).
p2preach natcheck --stun hub.example.org:3478,hub2.example.org:3478

# Common: no hub yet, use the public servers (they see your address).
p2preach natcheck --use-public-stun

# Advanced: the port a gateway will listen on, IPv4 only, JSON for a script.
p2preach natcheck --use-public-stun --ip 4 --port 47123 --json

# Run a responder on a public host (container or service, as an ordinary user).
p2preach stun-serve --listen :3478 --per-source 10 --global 2000
```

## Build

`cd P2P-AI-Nodes/Go && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/p2preach`. It uses the standard library
only, so the build downloads nothing. A Windows binary: add `GOOS=windows GOARCH=amd64`.

## Test evidence

- Cloud: 17 tests and a 60 s fuzz of the STUN parser, pass
  ([run](../../HistoryTest/runs/2026-11-16_160124Z_reach_9f4b823/RUN.md)).
- govulncheck: no vulnerabilities found ([run](../../HistoryTest/runs/2026-11-16_160606Z_reach_64df4fa/RUN.md)).
- Windows PC, real network, pass: IPv4 cone NAT (punching should work), IPv6 without translation, 28 to 37 ms to the
  public servers ([run](../../HistoryTest/runs/2026-11-16_160252Z_reach_9f4b823/RUN.md)). The cloud container blocks
  UDP, so a check there reports `no_udp`, which is the correct answer.
