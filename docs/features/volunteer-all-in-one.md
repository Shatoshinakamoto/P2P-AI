# All-in-one volunteer stack (`deploy/volunteer/`)

Status: **experimental, slice 1 of the design** (added 2026-11-12). Linux environments, plus the frame of the
Windows 11 VM release since 2026-11-12 (`setup.sh --windows`, [volunteer-windows-vm.md](volunteer-windows-vm.md):
the VM's runner, its node, Windows-only routing, Windows project copies with Desktop Commander's tools and the OS
inspection tools); Desktop Commander's tools come from the gateway bundle `desktop-commander`, the
Playwright container is the web runner's browser image (`setup.sh --browser`, [web-browse.md](web-browse.md)), the
secured Docker control for compose tests is the compose broker overlay (`compose.docker-tests.yml`, 2026-11-12,
[compose-broker.md](compose-broker.md)), and the comparison runs are in section 8 (see section 6).
Design document: [All-in-one volunteer node design](https://claude.ai/artifact/JoCsuDQn8qKTzkHgxUB7vb).

## 1. Overview

A volunteer gets one folder, `deploy/volunteer/`, and one command, `setup.sh`. Setup looks at the machine (GPU,
operating system, an Ollama already running there), turns on only the parts that machine can run, writes its
settings and secrets, starts the stack and then **checks that no container can reach the volunteer's network**. If
a check fails, the stack is stopped.

The same folder runs two ways:

| Mode | What runs | Who uses it |
|---|---|---|
| **Own gateway** (default) | node + a volunteer gateway on this machine; the API is on `https://127.0.0.1:8080` | a volunteer who runs a small network, a tester, the comparison runs |
| **Remote gateway** (`--gateway-url`) | the node only; it works for a gateway on another machine | a volunteer lending a computer to someone's network |

Parts that setup can turn on: the host's own Ollama through the Ollama guard (picked first when one answers, since
2026-11-15) or the bundled Ollama (CPU, NVIDIA, or AMD ROCm on Linux); the Linux sandbox (a hardened container with no network for code jobs, in the base image
or a `dev-core` toolkit image); the web runner with its egress proxy (public pages only); and the isolation probes.

**Two releases are planned** (decided by Pheonix on 2026-11-12):

- **Standard:** everything above, on any host that runs Docker.
- **With Windows:** the same stack plus an optional Windows 11 VM in a container (`setup.sh --windows`). It needs
  KVM: a Linux host with KVM, or Windows 11 with nested virtualization in Docker Desktop. Setup checks for KVM and
  stops with a clear message when it is missing. Part 1 (2026-11-12) installs the VM once through a
  Microsoft-only proxy and then runs it with no way out; a second node reaches the VM's job runner through a
  socket-only bridge, and work that asks for `"os": "windows"` runs there (parts 2 and 3). See
  [volunteer-windows-vm.md](volunteer-windows-vm.md); this page describes the standard stack.

There is no macOS environment. A test that asks for macOS runs in Linux as a labelled baseline, because macOS VMs are
allowed only on Apple hardware. For agent runs this is built (2026-11-12): a run with `"os": "macos"` works on the
project's Linux copy, its model is told that the work is a Linux baseline for macOS, and its view says
`"os_baseline": {"tested_on": "linux", "requested_os_tested": false, ...}` ([agent-runs.md](agent-runs.md),
"macOS runs are a Linux baseline").

It replaces the choice between `deploy/peer-node`, `deploy/everything` and `deploy/gateway` with profiles that setup
picks. Those folders stay until the comparison runs show the new layout is at least as good; retiring them is
Pheonix's call.

## 2. How it works

```mermaid
flowchart LR
  subgraph host[Volunteer's machine]
    subgraph backend[backend: internal, no host address]
      N[p2p-node] --- O[ollama / ollama-guard]
    end
    subgraph gwi[gw_internal: internal, no host address]
      N --- G[gateway TLS 8080, 8090]
    end
    subgraph webi[web_internal: internal, no host address]
      W[web runner] --- E[egress proxy]
    end
    S[sandbox: no network at all]
    N -. Unix socket .- S
    N -. Unix socket .- W
    G -->|gateway_public| L[127.0.0.1:8080 and :8090]
    E -->|web_out| I[public internet, ports 80 and 443]
    O -->|host_access, guard only| H[host's own Ollama]
    subgraph rel[relay_internal: internal, no host address; remote mode only]
      N --- R[gateway-relay]
    end
    R -->|gateway_egress, relay only| RG[remote gateway host:port only]
  end
```

- **Files.** `compose.yml` holds every service, each under a profile. Overlays add the GPU (`compose.nvidia.yml`,
  `compose.amd.yml`), the remote gateway (`compose.remote-gateway.yml`) or the test-only mock Ollama
  (`compose.mock-ollama.yml`). Setup writes `.env` with `COMPOSE_FILE` and `COMPOSE_PROFILES`, so a plain
  `docker compose up -d` in the folder starts the same set again.
- **Own gateway.** Setup makes a local CA with `ingress gencert` (no network, no capabilities, read-only root) and a
  server certificate for `gateway`, `localhost` and `127.0.0.1`. The gateway serves TLS on both ports. The node calls
  `https://gateway:8090` and checks the certificate against `gateway/ca.pem`. The gateway writes its public command
  key into the `gateway_pub` volume; the node, sandbox and web runner read it there and verify every signed job.
- **Remote gateway.** The node stays on internal networks and joins one more, `relay_internal`, whose only other
  member is `gateway-relay` (`p2pegress` in mode `gateway`, [egress-proxy.md](egress-proxy.md) section 2.1). The
  node's gateway connection is a CONNECT tunnel through the relay (`gateway_proxy`), with TLS end to end. The relay
  is the only container on the ordinary bridge `gateway_egress` and connects only to the gateway's `host:port`
  (public addresses only, or a private one with `--gateway-on-lan`). Before 2026-11-12 the node itself joined
  `gateway_egress`. The gateway's public key and optional CA come from the operator and are stored in `gateway/`.
- **Start.** Setup builds the images (unless `--no-build`), downloads the model once with `model-init` (the only
  service with a download route, and only while it runs), then `docker compose up -d --wait`.
- **Checks after start.** Setup checks that every internal network leaves its bridge without a host address, then
  runs one isolation probe on each internal network ([isolation-probe](../commands/isolation-probe.md)). Either
  failing stops the stack (exit 5).

## 3. How it is secure

Threat model (STRIDE, short): the volunteer's machine and LAN are the assets. The attacker is whoever sends work
through the gateway (prompts, code jobs, web fetches) or a compromised container. The goal of the layout is that no
container can reach the LAN, the router, the host, or cloud metadata, and that the node only does signed work.

| Control | How | Standard |
|---|---|---|
| No route out | Ollama, the node and the web runner sit only on `internal: true` networks; the sandbox has `network_mode: none` | NIST SC-7, AC-4; CIS Docker 5.x |
| No host address on internal bridges | `com.docker.network.bridge.inhibit_ipv4: "true"` on `backend`, `gw_internal`, `web_internal`; setup fails closed if an internal network has a host address | NIST SC-7, CM-6 |
| Isolation proven at every start | `isolation_probe.py` on each internal network: no default route; metadata, public, router, LAN, `host.docker.internal` and bridge addresses unreachable; needed peers reachable | NIST SC-7, CA-7 |
| Host Ollama reaches the host only | `ollama-guard` with `GUARD_HOST_ONLY=1` (default) refuses any upstream but `host.docker.internal`, forwards inference routes only | NIST SC-7, AC-3 |
| Internet only through the egress proxy | public addresses on ports 80 and 443, `docs` mode by default; never private, loopback or metadata addresses | NIST SC-7(5), OWASP SSRF (CWE-918) |
| Remote gateway only through the gateway relay | the remote-mode node has no route out; `gateway-relay` tunnels to the configured `host:port` only, refuses loopback, link-local and metadata always and private addresses unless `--gateway-on-lan`; `probe-relay` and the comparison's relay probe check it | NIST SC-7, AC-4; CWE-918, CWE-441 |
| TLS everywhere the token or admin key travels | own gateway: local CA, TLS on 8080 and 8090, the node requires HTTPS and verifies the CA; remote: `https://` only, optional CA or pin | NIST SC-8, CWE-319, CWE-295 |
| Signed work only | node, sandbox and web runner verify each job's Ed25519 signature with the gateway's public key | CWE-345, NIST SI-7 |
| Secrets are files | `secrets/` (0700) holds the enrollment token, admin key and signing key from the OS CSPRNG; mounted as Compose secrets; never in `.env`, never printed, never on a command line | CWE-522, CWE-526, CWE-532, CWE-214 |
| CA key never mounted | `tls/ca/ca.key` stays on the host; only `tls/server` is mounted, read-only | NIST SC-12, CWE-522 |
| Loopback ports only | the gateway publishes 8080 and 8090 on 127.0.0.1; `--serve-nodes` opens 8090 with node approval on | CIS Docker 5.13 |
| Hardened containers | non-root users, `cap_drop: [ALL]`, `no-new-privileges`, read-only root, memory, CPU and process limits | CIS Docker 5.3, 5.10–5.12, 5.25, 5.28; NIST AC-6 |
| No volunteer folder mounted | only this folder's `gateway/`, `tls/server/` and `isolation_probe.py`, read-only | CWE-552 |
| Pinned images | third-party images by digest (`ollama/ollama:0.40.13@sha256:…`) | SLSA, CIS Docker 4.2 |
| Off unless chosen | every optional part and every gateway developer feature | NIST CM-7 |

**The gap the tests found (2026-11-12).** Docker's `internal: true` removes the route out, but the host still has an
address on each internal bridge (`x.y.z.1`). A container on such a network reached a test service on the host
through that address. With `inhibit_ipv4` the bridge has no address, so the same container got `ENETUNREACH`. The
end-to-end test keeps showing both sides: a plain internal network reaches the host canary, the stack's networks do
not. See the HistoryTest runs in section 8.

This follows the project's standards. It is not a compliance claim; formal compliance needs an assessment.

## 4. How to use it

Linux or Git Bash on Windows, with Docker Engine or Docker Desktop and Compose 2.24 or newer.

```bash
cd deploy/volunteer
# Own gateway, Ollama chosen for this host, one Linux environment, one small model:
./setup.sh --models llama3.2:1b
# With developer tools (code runs and workspace tools for admin keys) and web documentation pages:
./setup.sh --models qwen2.5-coder:7b --linux dev-core-debian12 --web docs --dev-tools
# The Ollama already on this machine is used first, with any GPU (since 2026-11-15); force the bundled one:
./setup.sh --ollama bundled --models llama3.2:1b
# Lend the node to a gateway on another machine:
./setup.sh --gateway-url https://gw.example.org:8090 --gateway-id p2p-gateway \
    --pubkey-file ./gateway_public_key_hex --token-file ./enroll_token --models llama3.2:1b
```

Then, for the own gateway, make an API key and chat (the admin key never leaves `secrets/`):

```bash
curl --cacert tls/ca/ca.pem -H "Authorization: Bearer $(cat secrets/admin_key)" \
     -H 'Content-Type: application/json' -d '{"name":"me"}' https://127.0.0.1:8080/v1/admin/keys
python3 ../../scripts/volunteer_stack_check.py --model llama3.2:1b          # API and chat checks
python3 ../../scripts/volunteer_stack_check.py --model llama3.2:1b --sandbox # add code jobs (needs --dev-tools)
```

Every option: [volunteer-setup](../commands/volunteer-setup.md). Every setting:
[volunteer-compose](../configuration/volunteer-compose.md). Stop with `docker compose down` in the folder;
`docker compose down -v` also deletes the model and the gateway's data.

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| `ollama/ollama` | 0.40.13, pinned by digest (CPU and `-rocm`) | bundled Ollama | same pin as `deploy/peer-node`; not re-checked in this change |
| Project images | built from this repository: `gateway:go`, `node:go`, `sandbox:*`, `web-runner`, `egress`, `ollama-guard`, `ingress` | the stack | covered by the project's govulncheck and pip-audit runs; no new dependency |
| Docker Engine / Desktop, Compose | Compose 2.24+ (tested 5.6.1 with Engine 29.9.2) | runtime | user-installed; keep them current |
| Python 3 (standard library only) | 3.9+ (tested 3.13) | `isolation_probe.py`, `volunteer_stack_check.py` | no third-party package |

Playwright MCP 0.0.83 (Apache-2.0) was added on 2026-11-12 in the web runner's browser image, with Debian's Chromium;
the tarballs are pinned by SHA-256 and were checked for CVEs on that day ([web-browse.md](web-browse.md) section 5).
dockur/windows 6.06 (MIT) was added on 2026-11-12 for the "with Windows" release, pinned by digest; no live image
scan was possible that day, so its CVE status and the scan command are in
[volunteer-windows-vm.md](volunteer-windows-vm.md) section 5. Desktop Commander (MIT) was checked on 2026-11-12 and not added: 0.3.1 pulls 650 npm packages with 2 high and
4 moderate advisories. Since 2026-11-14 the real server is also an opt-in runner image with four read-only tools ([desktop-commander-upstream.md](desktop-commander-upstream.md)). Its tools come from the gateway's bundle `desktop-commander` by default
([tool-bundles.md](tool-bundles.md) section 1.1).

## 6. Limitations and known risks

- **Windows jobs only with the "with Windows" release.** The standard stack runs Linux jobs only. With
  `setup.sh --windows` the Windows 11 VM runs jobs, Windows project copies, Desktop Commander's tools and the OS
  inspection tools ([volunteer-windows-vm.md](volunteer-windows-vm.md) section 6 lists what it does not do yet; it
  has not yet run in a real VM on a KVM host). The Docker test broker is the overlay `compose.docker-tests.yml`
  with the gateway tool `compose_up_test` and `setup.sh --docker-tests` ([compose-broker.md](compose-broker.md)). Playwright MCP
  runs in the web runner's browser image since 2026-11-12 (`setup.sh --web docs|open --browser`,
  [web-browse.md](web-browse.md)); Chromium's own sandbox is off there, and the container is the sandbox. Desktop Commander's tools are offered in the Linux sandbox through the gateway bundle
  `desktop-commander` (2026-11-12, [tool-bundles.md](tool-bundles.md) section 1.1), and in the Windows VM on a
  project copied with `{"os": "windows"}` (all 16 tools). The comparison runs are in section 8.
- **The gateway's own network is ordinary.** `gateway_public` must be a normal bridge to publish ports, so the
  gateway container could reach the LAN. It runs only project code, never jobs, never dials nodes
  (`GATEWAY_P2P_ONLY=true`, no node URLs). Accepted risk; a host firewall rule can restrict it further.
- **Remote mode (fixed 2026-11-12):** the node used to join the ordinary `gateway_egress` bridge, and the comparison
  runs found that from there the default route, the cloud metadata address, a public address and router-style
  private addresses all answered, as for today's `deploy/peer-node`. Now only `gateway-relay` joins that bridge, and
  it opens a tunnel to the gateway's `host:port` and nothing else (section 8 has the before and after). What stays:
  the relay container itself is on an ordinary bridge and could reach the LAN if its code had a fault; it runs only
  the project's small `scratch` binary, as non-root with no capabilities. With `--gateway-on-lan` it can reach that
  one LAN address and port. `deploy/peer-node` (layout A) got the same relay later that day: its Go node joins only
  `backend` and `relay_internal`, and the relay is the only container on `gateway_egress`
  ([configuration/peer-node-compose.md](../configuration/peer-node-compose.md); TLS attach test with the relay probe:
  `HistoryTest/runs/2026-11-12_211219Z_peer-node_ce63d16`). The other node languages cannot use a relay and keep the
  old layout through `compose.direct-gateway.yml` (accepted risk, warned at setup). The comparison table in section 8
  was measured before that change; `volunteer_compare.sh` now runs the relay probe for layout A too.
- **Docker Desktop (Windows, macOS)** has no `DOCKER-USER` firewall chain, so the egress proxy's own checks are the
  only LAN control for web fetches. The probes still run.
- **Older engines.** `inhibit_ipv4` is an old bridge option; on Docker Engine before 28 the inspected gateway address
  may still be listed although the bridge does not get it, so setup checks the option there and the gateway field
  only from 28 on (the change in moby/moby#49261).
- **DNS.** Docker's embedded resolver may forward names; the probe reports a resolving public name as a warning.
- **Secrets on disk.** `secrets/` is protected by file permissions (mode 644 files in a 0700 folder, because the
  containers run as other users). Use full-disk encryption on shared machines.
- **The local CA** can issue certificates your browser trusts if you import `ca.pem`. Do not import it unless needed;
  keep `tls/ca/ca.key` private or delete it.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| `setup: .env exists (use --force ...)` | Run with `--force` to replace the settings, secrets and certificates; the running stack is stopped first |
| Exit 5, `probe-...: NOT isolated` | Read the JSON lines above it; a `"ok": false` line names the address that answered. See [isolation-probe](../commands/isolation-probe.md) |
| Exit 5, `internal network ... gives the host an address` | `compose.yml` was edited or the engine ignored `inhibit_ipv4`; restore the file and update Docker |
| Exit 3, Compose too old | Install Compose 2.24 or newer (`docker compose version`) |
| `--gpu amd works on Linux only` | On Windows and macOS install Ollama on the host; setup then uses it (`--ollama auto`, the default) |
| `an Ollama answers on 127.0.0.1 only` (Linux) | Containers on a native Linux engine reach the host on the bridge address. Start Ollama with `OLLAMA_HOST=<the printed address>:11434` (never `0.0.0.0`), or keep the bundled Ollama |
| Python 3.13 says `Missing Authority Key Identifier` | The certificate predates the 2026-11-12 gencert fix: run `setup.sh --force` |
| Chat answers 503 `no_capacity` right after start | The node is still warming the model; retry after a few seconds |
| `curl: (60) schannel: the revocation status is unknown` (Git Bash on Windows) | Add `--ssl-no-revoke`: the stack's local CA has no revocation list. The chain and host name are still checked; never use `-k`. More in [volunteer-setup](../commands/volunteer-setup.md#troubleshooting-on-windows-git-bash) |
| Node never attaches | `docker compose logs p2p-node gateway`; the node must reach `https://gateway:8090` and trust `gateway/ca.pem` |

## 8. Test evidence

- 2026-11-15, real PC (Windows, Docker Desktop 29.9.2, host Ollama 0.40.16): host Ollama picked by default, no bundled Ollama container, probes isolated, chat 4 of 4: [2026-11-15_073312Z_volunteer_3069a4a](../../HistoryTest/runs/2026-11-15_073312Z_volunteer_3069a4a/RUN.md); gateway-only role with a node-only copy joining over the LAN, unrouted until approved, then chat 4 of 4: [2026-11-15_073640Z_volunteer_3069a4a](../../HistoryTest/runs/2026-11-15_073640Z_volunteer_3069a4a/RUN.md).
- 2026-11-15, host Ollama first (`--ollama auto`): [2026-11-15_064108Z_volunteer_3d0526c](../../HistoryTest/runs/2026-11-15_064108Z_volunteer_3d0526c/RUN.md), 14 of 14 with stub programs.

- `HistoryTest/runs/2026-11-12_101500Z_volunteer-stack_0c4d733`: probe and guard unit tests, pass.
- `HistoryTest/runs/2026-11-12_101515Z_volunteer-stack_0c4d733`: end to end, **fail** (chat 503 while the node was
  warming; every isolation check passed); analysis in its notes.
- `HistoryTest/runs/2026-11-12_101902Z_volunteer-stack_bc5f8b5`: end to end after the retry fix, **pass**: setup,
  host-address check, three probes isolated, API, chat, code jobs as UID 10002 with no network, host canary (gap on a
  plain internal network, none on the stack's networks), teardown.
- Related: `HistoryTest/runs/2026-11-12_095537Z_ingress-gencert_ba2cf02` and `..._095624Z_ingress-gencert_ba2cf02`
  (the local CA fix this stack needed for Python clients).
- `HistoryTest/runs/2026-11-12_105803Z_volunteer-compare_b1c09bc`: the comparison runs below, **pass** (every layout
  measured).
- `HistoryTest/runs/2026-11-12_112920Z_node-pickup_47942a3`: instant pickup, Go gateway and Go node suites (vet for
  Linux and Windows, `-race`, govulncheck), **pass**.
- `HistoryTest/runs/2026-11-12_113228Z_volunteer-compare_47942a3`: first comparison with instant pickup; layout A's
  chats all failed (cause not found; read its notes), B and C valid. `..._113930Z_volunteer-compare_47942a3`: layout A
  alone with gateway and node logs, **pass**.
- `HistoryTest/runs/2026-11-12_114434Z_volunteer-compare_01a5ee9` (harness unit tests, **pass**) and
  `..._114440Z_volunteer-compare_01a5ee9`: the comparison after instant pickup, below, every layout measured.
- `HistoryTest/runs/2026-11-12_114933Z_volunteer-stack_75e6cd4`: the Windows certificate-mode fix (PC run rd14) and
  the Linux stack end to end, 31 checks, **pass**.
- `HistoryTest/runs/2026-11-12_115530Z_volunteer-compare_75e6cd4`: layout B alone with logs, **pass** (no 502 alone).
- `HistoryTest/runs/2026-11-12_115915Z_node-pickup_d8783f5` (Go suites with the departed-node fix, **pass**) and
  `..._120154Z_volunteer-compare_d8783f5`: the comparison after that fix, below, every layout measured.
- `HistoryTest/runs/2026-11-12_122823Z_gateway-relay_444e64c`: the gateway relay's Go tests, `p2pegress --check`,
  the node entrypoint and setup.sh option checks, **pass**.
- `HistoryTest/runs/2026-11-12_122953Z_volunteer-compare_e9d5929`: first comparison with the relay; B clean and
  isolated, layout A's chats refused (read its notes). `..._123558Z_volunteer-compare_d722c95`: layout A three times
  with container logs, clean. `..._124046Z_volunteer-compare_63c7b65`: the final comparison, below, **every layout
  clean**.
- Windows VM frame (2026-11-12): the runs listed in [volunteer-windows-vm.md](volunteer-windows-vm.md) section 8,
  last `HistoryTest/runs/2026-11-12_164625Z_windows-vm_eacefb5` (entry wrapper, 32 cases) and
  `..._164717Z_windows-vm_eacefb5` (the overlay in Docker without KVM, 16 checks), **pass**.

### Comparison with today's layout (2026-11-12)

[`scripts/volunteer_compare.sh`](../commands/volunteer-compare.md) measured three layouts with the same code, in the
cloud test container, with the mock Ollama (so the times are the gateway, node, TLS and scheduling plumbing, not a
model): **A** today's `deploy/peer-node` with a separate `deploy/gateway`; **B** the all-in-one node in remote mode
against that same gateway; **C** the all-in-one stack with its own gateway. 20 sequential chats, then 8 client
threads (one key each) for 20 s, then 5 code jobs.

| Measure | A: peer-node + gateway | B: all-in-one node + gateway | C: all-in-one stack |
|---|---|---|---|
| setup time (s, images prebuilt) | 10.1 | 7.7 | 14.4 |
| sequential chat p50 / p95 (ms) | 5013 / 5019 | 5013 / 5024 | 5013 / 5033 |
| concurrent good answers per second | 1.17 | 1.21 | 1.49 |
| concurrent p50 / p95 (ms) | 5547 / 5558 | 5545 / 5575 | 5046 / 5057 |
| concurrent failures | 6 empty answers, one 429 | 5 empty answers, two 429 | 1 empty answer, one 503 |
| code job p50 (ms) | 5012 | 5008 | 5013 |
| containers / memory in use (MiB) | 4 / 50.4 | 4 / 50.5 | 4 / 60.7 |
| node networks isolated | `backend` yes, `gateway_egress` **no** | `backend`, `gw_internal` yes, `gateway_egress` **no** | `backend`, `gw_internal` yes |

What this shows:

- **Every job waits for the next heartbeat.** Nodes fetch work in their heartbeat answer every
  `P2P_NODE_HEARTBEAT_S` (5 s), so one request at a time takes about 5 s in every layout; the layouts differ by
  milliseconds. Instant pickup (the gateway holds the heartbeat open until work arrives) was chosen on 2026-11-12;
  the results with it are below.
- **Empty answers returned as success.** Under concurrent load, some chats came back `200` with no text
  (`no_text_samples` in the reports: `finish_reason` `stop`, `content` null). Cause, confirmed by running B again with
  a raised limit (no failures then): the gateway's per-IP limit (20/s, burst 40) also counted the node's own token
  events, which share one address with the clients in A and B and are many per job in C; a refused token event was
  lost and the gateway did not notice. Fixed next: the gateway checks every answer against the node's
  `result_sha256` and token-event count and fails the job instead, and a node with a live session gets its own,
  larger bucket.
- **Isolation.** Only C keeps every node network isolated. A and B need an ordinary network to reach a separate
  gateway, and from it the node could reach the LAN and the cloud metadata address (section 6).
- **Footprint.** All three run four containers. C costs about 10 MiB more (its own gateway), and its setup takes
  about 4 s longer, mostly the local CA and certificate.

### After instant pickup (2026-11-12)

The same comparison with the Go gateway holding each heartbeat until work arrives and dropping a node that leaves
(`HistoryTest/runs/2026-11-12_120154Z_volunteer-compare_d8783f5`). The harness now paces sequential chats at one
every 250 ms (under the per-key limit) and labels each error with the gateway's error code.

| Measure | A: peer-node + gateway | B: all-in-one node + gateway | C: all-in-one stack |
|---|---|---|---|
| sequential chat p50 / p95 (ms), before | 5013 / 5019 | 5013 / 5024 | 5013 / 5033 |
| sequential chat p50 / p95 (ms), after | 11.1 / 14.0 | 10.8 / 13.1 | 11.2 / 12.8 |
| sequential errors, after | none | none | none |
| concurrent good answers per second, before / after | 1.17 / 3.03 | 1.21 / 3.03 | 1.49 / 3.10 |
| concurrent p50 / p95 (ms), after | 34.6 / 41.2 | 33.9 / 41.4 | 35.9 / 43.4 |
| concurrent errors, after | 383 × `429 rate_limit_exceeded`, 377 × `503 no_capacity` | 383 × `429 rate_limit_exceeded`, 377 × `503 no_capacity` | 377 × `429 rate_limit_exceeded`, 375 × `503 no_capacity` |
| code job p50 (ms), before / after | 5012 / 25.1 | 5008 / 30.5 | 5013 / 26.2 |
| empty answers returned as success, after | 0 | 0 | 0 |

What this shows:

- **A job reaches the node in milliseconds.** One request at a time now takes about 11 ms through the gateway, the
  node and the mock Ollama, against about 5 s before, in every layout. Code jobs went from about 5 s to about 30 ms.
- **Throughput is now set by the safety limits, not the plumbing.** The 429 and 503 answers in A and C are the limits
  working as designed (CWE-770): each client key may send 5 requests a second (burst 10), the gateway takes 20 a
  second from one address (all client threads share one here), and a node takes 60 jobs a minute and 2 at a time
  (`rate_limit_per_min`, `max_concurrent_jobs`). The about 3 good answers a second over these 20 s are what was left of
  the node's burst of 60 plus its refill of 1 a second; sustained, one node takes 1 job a second by default. With a
  real model an answer takes seconds, so these limits rarely bind.
- **No empty answers.** The integrity check (attached answers checked against `result_sha256`) and the per-peer
  bucket removed the empty `200` answers of the first runs.
- **A node that leaves is dropped at once.** Before this fix, layout B (run right after layout A on the same
  gateway) answered 6 chats with `502 upstream_error` and slowly: A's node had stopped, but the gateway kept it
  routable for the whole heartbeat timeout (30 s), and work sent to it waited and failed. Layout B alone had no 502
  (run `115530Z`). The gateway now takes a node out of routing as soon as it closes its held heartbeat, and a request
  waiting for that node fails over within a second; B then matched A and C. On a real network this is what a
  volunteer sees when a node is switched off: its jobs move on at once.
- **Layout A once failed every chat** (run `113228Z`) and passed in the four runs after it; the cause is not known.
  That run kept only status codes; the harness now records the gateway's error code, so a repeat would show more.
- **The layouts now perform the same.** With the mock Ollama, A, B and C are within a millisecond of each other; the
  differences that remain are isolation (only C keeps every node network isolated) and footprint (section 8 above).

### With the gateway relay (2026-11-12)

Layout B's node no longer joins an ordinary bridge: it reaches the separate gateway only through `gateway-relay`
(`HistoryTest/runs/2026-11-12_124046Z_volunteer-compare_63c7b65`, images rebuilt from the commit first).

| Measure | A: peer-node + gateway | B: all-in-one node + gateway | C: all-in-one stack |
|---|---|---|---|
| sequential chat p50 / p95 (ms) | 11.0 / 13.1 | 11.8 / 14.0 | 11.7 / 18.4 |
| concurrent good answers per second | 3.03 | 3.07 | 3.04 |
| code job p50 (ms) | 24.3 | 30.4 | 25.9 |
| containers / memory in use (MiB) | 4 / 59.7 | 5 / 54.7 | 4 / 63.7 |
| node networks isolated | `backend` yes, `gateway_egress` **no** | `backend`, `gw_internal`, `relay_internal` yes | `backend`, `gw_internal` yes |
| through the relay | - | the gateway's node port opened; the host's API and SSH ports, `1.1.1.1:443`, `169.254.169.254:80` and an unlisted name refused (403) | - |

What this shows:

- **The remote-mode node is now isolated like the stack with its own gateway.** Every network B's node joins is
  internal, and the probe on each found no way out. The one way out is the relay, and it opened a tunnel only to
  the gateway's address.
- **The relay costs almost nothing.** The tunnel stays open (keep-alive and held heartbeats), so a chat goes through
  in about 12 ms, within a millisecond of A and C. It adds one container of about 4 MiB.
- **Layout A's refusals.** In two earlier runs (`113228Z`, `122953Z`) layout A's node got every chat refused with
  `503 no_capacity` while its code jobs worked; four later runs of A were clean. The cause is not found. The harness
  now keeps every container's log and asks the gateway's scheduler why it skipped a node after a `no_capacity`
  refusal, so the next occurrence will say. Layout A is today's `deploy/peer-node`, which this change does not touch.

