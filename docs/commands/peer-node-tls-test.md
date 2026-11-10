# `scripts/peer-node-tls-test.sh`: remote peer node over TLS, on one Linux host

## Purpose

Tests the production layout end to end: the public gateway ([`deploy/gateway/compose.yml`](../configuration/gateway-compose.md), TLS on both ports, node approval on) and a peer node set up by the one-command installer ([`deploy/peer-node/setup.sh`](peer-node-setup.md)). The two run as separate Compose projects that share nothing. The node reaches the gateway only through the gateway's published port on the host's Docker bridge address, the way a node on another machine reaches a remote gateway, and verifies the certificate against a test CA and a pin. Then [`deploy/smoke.py`](compose-smoke.md) runs against the gateway API over https.

It is stage 1 of the [two-host TLS test plan](../testing/two-host-tls-test-plan.md). It does not replace the run on two real machines.

## Synopsis

```bash
scripts/peer-node-tls-test.sh [--no-build] [--keep] [--lang LANG] [--sandbox] [--multi-os]
```

| Option | Default | Allowed values | What it does |
|---|---|---|---|
| `--no-build` | build | | Use the existing images `p2p-ai/gateway:go`, `p2p-ai/node:<lang>` and `p2p-ai/node:dev` instead of building them from `deploy/Dockerfile.*`. |
| `--keep` | clean up | | Leave both Compose projects running and keep the temporary folder, for inspection. Its path is printed. |
| `--multi-os` | off | | Instead of the smoke: runs `setup.sh --sandbox dev-core-debian12,dev-core-ubi9,dev-core-ubuntu2604` (implies `--sandbox`), checks that all six containers run, that each runner has only loopback, and that the gateway lists three attached nodes with three names and three different peer ids. With `--no-build` it needs `p2p-ai/sandbox:dev-core-<os>` too. |
| `--lang` | `go` | `go`, `rust`, `cpp`, `typescript`, `python` | Node image to test. The Rust node does not support the CA file and pin yet, so `rust` fails the setup step by design. |
| `--sandbox` | off | | Also tests the peer's sandbox runner: the gateway gets `GATEWAY_EXEC=all` (test only), `setup.sh` runs with `--sandbox base --sandbox-image p2p-ai/sandbox:dev`, and the smoke runs its sandbox checks (`SMOKE_SANDBOX=1`) over https. Needs `--lang go`; builds `deploy/Dockerfile.sandbox` too, or with `--no-build` needs the image `p2p-ai/sandbox:dev`. |
| `-h`, `--help` | | | Print the header and exit. |

## Privileges and requirements

An ordinary user who may use Docker. Needs Linux Docker Engine with Compose v2 (it uses the address of the default `bridge` network), `openssl` and `curl`. Docker Desktop is not supported by this script: its bridge address is not reachable from the host.

Ports `18080` (API) and `18090` (node port) are published on the bridge address only, not on every interface.

## What it checks

| # | Check |
|---|---|
| 1 | The gateway node port answers over https verified against the test CA |
| 2 | The node port refuses plain http |
| 3 | A client without the test CA is refused (certificate verification works) |
| 4 | The gateway published its public key (read out of band with `docker compose exec`, the way an operator hands it over) |
| 5-8 | `setup.sh` refuses an `http://` URL (exit 2), a public key the gateway does not have (exit 4), a wrong certificate pin (exit 4) and the token as an argument (exit 1) |
| 9 | `setup.sh` sets up and starts the node with the CA file and the correct pin (exit 0) |
| 10-12 | `secrets/` is 0700, the token is not in `.env`, `p2p-node` is running |
| 13 | `deploy/smoke.py` over https with approval on: the new node gets no work (503), the admin approves it with limits, routing uses the limits, a chat completes gateway → node → (mock) Ollama, keys are rejected and revoked correctly, revoking the approval removes the node from routing (16 checks) |
| 14 | With a wrong token in `secrets/enroll_token`, the gateway logs `hello refused (bad enrollment token)` |
| 15-16 | With `--sandbox`: the `sandbox` container is running and has no network interface but loopback. The smoke (13) then also runs a job through gateway → node → runner over https and checks no network, read-only root, the sandbox user, step timeout, no leftover processes, a refused shell string, cancel after the client leaves, and the gateway's toolchain probe |

The peer node runs with `compose.tls-test.yml`, which replaces Ollama with the test-only mock from `p2p-ai/node:dev` and makes `model-init` a no-op. Everything else (node image, entrypoint, token secret, networks, hardening) is the production file.

## Exit codes and output

`PASS <check>` or `FAIL <check>` per line, the smoke output indented, then `ALL PASS` (exit 0) or `<n> FAILED` (exit 1). Exit 2 for a bad option, 3 for a missing tool or bridge address.

## Security

* Test material only: a throwaway CA, key pair and random secrets in a `mktemp -d` folder, removed on exit (unless `--keep`). Nothing is written into the repository.
* TLS verification is never turned off: curl, `setup.sh`, the node and `smoke.py` (through `SSL_CERT_FILE`) all verify against the test CA.
* The certificates carry the extensions a strict verifier needs (CA basic constraint and key usage, leaf key usage, server auth, key identifiers); Python 3.13 refuses certificates without them.
* The mock Ollama is test only and keeps every container restriction.

## Examples

```bash
scripts/peer-node-tls-test.sh                 # build the images, run, clean up
scripts/peer-node-tls-test.sh --no-build      # reuse images built earlier
scripts/peer-node-tls-test.sh --lang python --keep
```

## Results

| Date | Host | Images | Result |
|---|---|---|---|
| 2026-11-08 | Linux, Docker Engine 29.9.2, Compose v5.6.1 (cloud test container) | Gateway and Go node binaries built from this commit and copied onto the same pinned `alpine:3.24` base as `deploy/Dockerfile.gateway.go` and `Dockerfile.node.go`, with the real entrypoint; the image build itself could not download packages in that container. Tools image: `python:3.13-slim` with `smoke.py` and a standard-library copy of the mock Ollama. | **ALL PASS**: 13 checks plus smoke 16/16 |
| 2026-11-08 | Linux, Docker Engine 29.9.2 (cloud test container) | `--no-build --sandbox`, commit of the peer-node sandbox change: Go gateway, Go node, mock-Ollama/tools and base sandbox runner images built in that container from the repository's Dockerfiles with the same pinned base digests (mirror registry, dependencies supplied offline) | **ALL PASS**: 16 checks plus smoke 38/38 over https with approval on, including the sandbox run, isolation, cancel and probe checks |
| 2026-11-10 | Linux, Docker Engine 29.9.2 (cloud test container) | `--no-build --multi-os`: Go gateway and Go node binaries built from this branch onto the pinned `alpine:3.24` base; the three runners and the mock Ollama are stand-ins (the real images could not be built: no route to the Debian snapshot archive or PyPI) | **ALL PASS**: setup checks, all six multi-OS containers running, three runners with only loopback, three attached nodes with three names and peer ids, wrong token refused |

A run with the images built by the Dockerfiles (`scripts/peer-node-tls-test.sh` without `--no-build`) on a Linux machine with normal network access is pending: the maintainer runs it manually (decided 2026-11-08) and adds a row to this table.

## Troubleshooting

* **`cannot find the Docker bridge address`**: the default `bridge` network is missing or uses IPv6 only. Docker Desktop: not supported, see above.
* **`setup.sh sets up and starts the peer node` fails with exit 4**: the node container cannot reach the bridge address, often a host firewall dropping traffic from Docker networks to the host. Allow it for the test ports.
* **smoke fails with `CERTIFICATE_VERIFY_FAILED`**: the CA file is not readable inside the container (the script makes it 0644) or the certificate lacks an extension.
