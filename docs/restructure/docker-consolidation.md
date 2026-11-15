# Plan: one optimized Docker setup for nodes and gateways

<!--
  Purpose: the plan for folding the release Docker setups into deploy/volunteer, using the host's own Ollama first,
  and making the images smaller and faster to start. Part of the restructure (docs/restructure/README.md).
  Trust boundaries: the volunteer host and its LAN, the host's Ollama, the Docker engine socket, the gateway's keys.
  Controls planned: internal networks (NIST SC-7), host-only Ollama guard (CWE-918), least functionality through
  profiles (NIST CM-7), images pinned by digest (SLSA, NIST SA-12/SR-4), non-root and read-only containers (CIS Docker 5.x).
-->

**Status:** plan, 2026-11-15. Nothing is built yet. Back to the [restructure goals](README.md).

## 1. Where we are

Counted on main at 5b93479 (2026-11-15):

| Where | Compose files | What they are for |
|---|---|---|
| `docker-compose.yml`, `docker-compose.direct.yml` | 2 | Root development stack |
| `deploy/*.yml` | 12 | Development and test stacks: load, multi-node, negative, restart, federation, hub site, egress, host Ollama, Ollama port |
| `deploy/peer-node/` | 15 | Lend a computer to a remote gateway: GPU, AMD, host Ollama, direct gateway, three OS images, each crossed with the others |
| `deploy/volunteer/` | 9 | The all-in-one: node, own or remote gateway, Ollama, sandboxes, web, Docker tests, Windows VM |
| `deploy/gateway/`, `deploy/everything/`, `deploy/sharded/` | 3 | Public gateway, one-host HTTPS bundle, sharded runtime |

There are also 36 product Dockerfiles (34 in `deploy/`, plus the web app and the sharded runtime). Of the Compose files,
four folders are things a volunteer or operator might run: `deploy/peer-node`, `deploy/gateway`, `deploy/everything` and
`deploy/volunteer`. The rest are for developers and tests.

`deploy/volunteer` already does most of what the design doc asked for: profiles, an own gateway with local TLS or a
remote gateway through `gateway-relay`, GPU detection, the Ollama guard, the sandboxes, the web tools, the Docker test
broker, the Windows VM and an isolation probe after every start ([features/volunteer-all-in-one.md](../features/volunteer-all-in-one.md)).
What it does not do yet is listed in section 4.

## 2. The target

```mermaid
flowchart LR
  App[Desktop app or setup script] -->|writes .env, secrets, starts profiles| V[deploy/volunteer]
  V --> N[Go node]
  V --> G[Go gateway, profile gateway]
  N --> Guard[ollama-guard] --> HO[(Host Ollama)]
  N -.->|only when no host Ollama| BO[(Bundled Ollama, profile ollama)]
  N --> S[Linux sandboxes, profile linux]
  N --> W[Web runner + egress proxy, profile web]
  N --> VM[Windows VM, profile windows]
```

* **One release folder**, `deploy/volunteer`, run in one of three roles: **node** (works for a remote gateway),
  **gateway** (a public gateway with no local node), or **node and gateway** (today's default).
* **Two releases** from that folder, as decided on 2026-11-12: standard, and with Windows.
* `deploy/peer-node`, `deploy/gateway` and `deploy/everything` stay until the PC comparison runs show the new layout is
  at least as good; removing them is Pheonix's call (from the design doc). Development and test stacks stay.

## 3. Host Ollama first

Today setup uses the host Ollama only when no GPU can be passed into Docker and an Ollama answers on
`127.0.0.1:11434`. The new order is:

1. **`--ollama host`** or **`--ollama bundled`** given: use that.
2. **An Ollama answers on the host**: use it through `ollama-guard`, on every OS and with any GPU. The host Ollama
   already sees the GPU (NVIDIA, AMD, Apple, or the CPU), so this is never more restrictive than the container, and the
   models are not stored twice.
3. **No host Ollama**: start the bundled Ollama, with the NVIDIA or AMD overlay when one is found, as today.

What setup and the app check before they pick the host path, and print:

| Check | Why |
|---|---|
| `GET /api/version` answers and the version is at least the one we test with | An old Ollama may lack an API the node calls |
| The models in `P2P_NODE_MODELS` are on the host (`/api/tags`), or setup prints the `ollama pull` to run on the host | The guard refuses `pull` from containers on purpose |
| The Ollama listens on loopback, or on the Docker bridge address only, never on `0.0.0.0` (a warning: setup cannot close it) | An Ollama on all addresses is open to the LAN |
| The guard's own start check passes (upstream is this host) | Stops a LAN address being used by mistake (CWE-918) |

**Open item, Linux.** On Docker Desktop (Windows, macOS) `host.docker.internal` reaches the host's loopback, so an
Ollama on `127.0.0.1` just works (tried on the PC on 2026-11-15,
[run](../../HistoryTest/runs/2026-11-15_073312Z_volunteer_3069a4a/RUN.md)). On a native Linux engine `host-gateway` is the bridge address (such as `172.17.0.1`),
and an Ollama bound to `127.0.0.1` is not reachable from containers. The plan is to ask Linux volunteers to bind Ollama
to the bridge address only (`OLLAMA_HOST=172.17.0.1:11434`, printed by setup with the exact address), never to
`0.0.0.0`, and to test this on a Linux host before it ships. If that is not acceptable, the bundled Ollama stays the
Linux default.

**Model privacy.** The Go node advertises only the models in `P2P_NODE_MODELS` and never unloads the volunteer's own
models ([features/host-ollama.md](../features/host-ollama.md) section 6). The other node languages still advertise
every loaded model, so setup and the app warn when one of them is picked with the host Ollama until they are fixed.
Pheonix decided on 2026-11-15 to keep all five node languages selectable with Go as the default.

## 4. Steps

Each step is one pull request with tests archived in HistoryTest.

1. **Host Ollama first** (section 3) in `setup.sh` (done 2026-11-15; host-Ollama checks warn rather than stop, since
   the volunteer owns that Ollama), plus `--ollama auto|host|bundled` replacing `--host-ollama`
   (kept as an alias for one release), and `--node-lang go|python|typescript|rust|cpp` (default `go`) as in
   `deploy/peer-node`. Tests: the setup unit tests with a fake Ollama on loopback, the isolation probe.
2. **`setup.ps1` for `deploy/volunteer`.** Windows volunteers run `setup.sh` in Git Bash today. A PowerShell setup with
   the same options and checks, as `deploy/peer-node/setup.ps1` already has. Tests on the PC, PowerShell 5.1 and 7.
   **Done 2026-11-15, changed to a launcher**: `setup.ps1` finds Git Bash and runs `setup.sh` with the same options, so
   there is one implementation and one options list to keep current (a full copy would drift). It refuses token
   options that would expose the token and never runs the WSL `bash.exe`
   ([commands/volunteer-setup-ps1.md](../commands/volunteer-setup-ps1.md)). Tested on the PC in PowerShell 5.1 and 7.7.
3. **Gateway role.** A `--role node|gateway|both` option: `gateway` runs the gateway with the public settings of
   `deploy/gateway/compose.yml` (TLS on 8080 and 8090, node approval on, presets) and no node. Tests: the TLS test and
   the smoke tests that `deploy/gateway` uses today, pointed at the new folder.
   **Done 2026-11-15 in `setup.sh`**: `--role gateway` needs `--public-host`, publishes 8090 with approval on, runs
   no node (`P2P_NODE_SCALE=0`, a count rather than a profile so older `.env` files keep their node), refuses
   node-only options, and prints what node operators need without the token. Still open: the `deploy/gateway` presets
   as options, and the TLS and smoke tests against a started gateway-only stack.
4. **Image work** (section 5), with a budget test that fails when an image grows past its limit.
5. **Settings file and options list for the app.** setup reads and writes one documented `.env` and `secrets/`
   layout, so the desktop app and the script make the same files. `deploy/volunteer/options.json` lists every choice
   with its hint, profile or setting, needs and conflicts ([restructure goals section 7](README.md#7-the-app-is-the-front-door-options-live-in-one-list)).
   Overlays that only set values fold into `compose.yml`, and the reference page for running without the app is
   generated from the list.
6. **PC comparison runs** with a real model and the GPU, layouts A, B and C from the design doc. Then Pheonix decides
   about the old folders, and `dockers.md` is rewritten around the one setup.

## 5. Optimizing the images

| Change | Effect |
|---|---|
| Five node images on the same pattern (one per language, Go the default) and one default gateway image (Go) | Each image is as small as its language allows; the volunteer pulls only the one picked |
| Static Go binaries on a minimal pinned base (distroless or UBI micro, by digest) | Smaller images, fewer packages to patch, no shell in the runtime image |
| One shared pinned base for the Python helpers (`ollama-guard`, probes, egress) | One base to update; layers shared on disk |
| BuildKit cache mounts for Go modules and npm, and `.dockerignore` checks | Faster rebuilds; no stray files in images |
| Sandbox images pulled only for the profiles that are on | A standard volunteer downloads one 1 to 3 GB sandbox image, not all of them |
| Health checks on every service, including the node (it has none today) | The app and `depends_on` can tell when a part is ready |
| Images published by digest with an SBOM and a signature through the release process | The app pulls exactly what was tested (SLSA) |

Start-time and size budgets are measured first on the current images and recorded in HistoryTest, so each change can
be compared with the same machine and model.

## 6. How it stays secure

Nothing in the volunteer design's isolation changes: internal networks with `inhibit_ipv4`, the sandbox with no
network, the egress proxy and the guard as the only ways out, the isolation probe after every start, non-root
containers with all capabilities dropped and a read-only root, ports on 127.0.0.1 unless the gateway serves nodes.
New in this plan:

* The host-Ollama checks in section 3, which stop setup when the host Ollama listens on all addresses (NIST SC-7).
* The gateway role publishes only the gateway's two TLS ports and turns node approval on (NIST AC-3, CWE-306).
* A volunteer pulls only the node image they picked, and the release scans all five (NIST CM-7, RA-5).

## 7. Risks

* Host Ollama on Linux needs the bridge-address binding (section 3). Until tested, bundled stays the Linux default.
* The host Ollama is shared with the volunteer's own use. A heavy local job slows the node; the node's admission
  limits and the gateway's failover handle it, but it shows up as slower answers.
* Retiring the old folders breaks anyone who scripted against them. They stay until the comparison runs and Pheonix's
  call, and the release notes give the new commands.
