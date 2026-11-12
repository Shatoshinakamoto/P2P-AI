# The compose broker: running a checked compose file on a volunteer's Docker engine

Status: **broker and node half built 2026-11-12** (`p2pcompose` 0.1.0, node `compose_socket`, volunteer overlay
`deploy/volunteer/compose.docker-tests.yml`, profile `docker-tests`). The gateway half (the `compose_up_test` tool
in the `compose-lab` toolkit) and `setup.sh --docker-tests` are the next change; until then nothing sends a test.
Requested by Pheonix on 2026-11-11 ("someone may need docker tests done and verify their compose works", with no
"backdoor access to the volunteer's filesystem" or LAN). Decided by Pheonix on 2026-11-11: tested stacks run on the
volunteer's own Docker behind a broker, not in a nested engine. Design:
[node-net-compose-desktop-design.md](node-net-compose-desktop-design.md), part B, step 5. Command and settings:
[commands/p2pcompose.md](../commands/p2pcompose.md),
[configuration/volunteer-compose.md](../configuration/volunteer-compose.md) ("Docker tests overlay").

Code: `P2P-AI-Nodes/Go/cmd/p2pcompose/` (the program), `P2P-AI-Nodes/Go/internal/composebroker/` (`policy.go` the
allow-list, `plan.go` the plan, `engine.go` the Engine API client, `run.go` one test, `server.go` the socket API),
`P2P-AI-Nodes/Go/internal/node/compose_client.go` (the node's forwarding), `deploy/Dockerfile.compose-broker`.

## 1. Overview

`compose_check` ([compose-lab.md](compose-lab.md)) turns a compose file into a safe version. The broker runs that
safe version on the volunteer's machine and answers the question "does my stack come up, and does it answer?":

1. The gateway signs a `compose_up_test` command holding the sanitized document and one check.
2. The node applies its own rules and passes the signed envelope, unchanged, to the broker over a Unix socket.
3. The broker verifies the signature, checks the document again, pulls the images, starts the stack on networks
   that reach nothing but each other, runs the check, collects states, exit codes and the end of each log, and
   removes everything it made.

The broker is the only part of the volunteer stack that holds the Docker engine's socket. The node never does, and
no test container ever does.

## 2. How it works

```mermaid
flowchart LR
  GW[gateway] -- "signed compose_up_test" --> N[p2p-node]
  N -- "same envelope, Unix socket<br/>/run/p2p-compose/compose.sock" --> B["compose-broker<br/>network_mode: none"]
  B -- "Engine API, /var/run/docker.sock" --> E[(volunteer's Docker engine)]
  E --> S["test stack: internal networks,<br/>tmpfs volumes, no capabilities"]
  B -- "states, exit codes, bounded logs" --> N --> GW
```

**The node** (`compose_client.go`), for each `compose_up_test`:

- refuses it with `permission_denied` / `compose_tests_disabled` when `compose_socket` is not set (the default);
- applies the node's mode (`DISABLED` refuses) and its origin rule, the same as for `run_job`;
- runs one test at a time (`resource_exhausted` otherwise);
- asks the broker `GET /v1/compose/info` before every test, and refuses with `unavailable` unless the broker reports
  network `none` and a usable engine;
- sends `{"envelope": ...}` to `POST /v1/compose/test` and relays the answer, at most 2 MiB, with only known error
  codes and a message of at most 200 characters (otherwise a fixed sentence).

The node's capabilities carry a `compose` record (the broker's info) only while the broker is reachable, isolated
and has a usable engine; the node checks again at most every 30 s and sends new capabilities when that
changes.

**The broker** (`server.go`, `plan.go`, `run.go`), for each request:

| Step | What happens | Refusal (`code` / `reason`) |
|---|---|---|
| Envelope | Ed25519 signature of the gateway, gateway id, expiry, its own replay cache; only type `compose_up_test` | `unauthenticated`, `permission_denied`, `expired`, `replay` (403); other type 400 |
| Request | `request_id` `ct_<16-64 hex>`, `compose`, optional `check {service, command}`, `timeout_s` 30 up to the volunteer's limit (default 300) | `invalid_argument` (400) |
| Engine | Linux engine, Docker 26.0 or later, API 1.41 or later (1.47 used when the engine has it) | `unavailable` / `engine` (503) |
| Allow-list | the gateway's `sanitizeCompose`, run again (a checked copy in `policy.go`) | `refused` / `policy` |
| Plan | image names `registry/path:tag` or `@sha256:`, registry on the volunteer's list, no address, port or `localhost`; commands, healthchecks, profiles, `depends_on` without circles; budgets for services, memory, CPU, volumes | `refused` / `image_name`, `registry`, `command`, `healthcheck`, `profiles`, `services`, `memory`, `cpu`, `volumes`, `depends_on` |
| Pull | anonymous (no credentials); a digest-pinned image already present with that repository's digest is not pulled again, a tag is always pulled; the image must carry a digest of the repository it names; the images' total size within the budget | `pull_failed` / `rate_limited`, `not_found`, `denied`, `pull`; `refused` / `image_origin`, `image_budget` |
| Networks | each `internal`, `com.docker.network.bridge.inhibit_ipv4`, no IPv6; inspected after creation: it must be internal and hold no host address | `refused` / `network_unsafe` |
| Volumes | each a `local` volume of type `tmpfs` with a size, `nosuid`, `nodev`; anonymous volumes and the image's own `VOLUME` paths become sized tmpfs mounts too | `internal` / `volume` |
| Containers | created by image ID with fixed hardening (below), started in `depends_on` order (`service_started`, `service_healthy`, `service_completed_successfully`) | outcome `start_failed` |
| Check | `exec`: the command in the named service once the stack is up (exit 0 passes); `exit`: wait for the named service to end (exit 0 passes); no check: every service up (and healthy where it has a healthcheck) | outcome `failed`, `unhealthy`, `timeout` |
| Watchdog | every 5 s the containers' written bytes (`SizeRw`) against the disk budget | outcome `disk_budget` |
| Report | per service: image, image ID, state, health, exit code, OOM kill, the last 16 KiB of its log; the check's first 32 KiB of output | |
| Clean-up | everything with the label `io.p2p-ai.compose-test=<id>` (containers, then networks, then volumes) in a fresh 90 s context, whatever happened; then the images this test pulled new, unless `P2P_COMPOSE_KEEP_IMAGES=1` | `cleanup: partial` in the result |

Every container gets, whatever the document says: `CapDrop: ALL`, no `CapAdd`, not privileged,
`no-new-privileges:true`, private IPC and cgroup namespaces, no host PID, UTS or user namespace, no port, no device,
no DNS or host entry, no bind, no `volumes_from`, no link, `restart: no`, memory equal to swap, CPU (`NanoCpus`) and
process limits, `OomScoreAdj` 500 (the kernel kills a test before the volunteer's programs), `json-file` logs of at
most 1 MB, `nofile` 4096.

The broker starts with a **sweep**: anything left with the test label by a broker that crashed or was killed is
removed before the first test.

**Answer** (status 200 for a test that ran, whatever its outcome):

```json
{"ok": true, "result": {
  "request_id": "ct_0123456789abcdef", "outcome": "passed",
  "services": [{"name": "api", "image": "busybox@sha256:...", "image_id": "sha256:...", "state": "running",
                "health": "healthy", "logs": "..."},
               {"name": "app", "image": "...", "state": "running", "logs": "..."}],
  "check": {"service": "app", "mode": "exec", "exit_code": 0, "output": "ok"},
  "findings": [], "duration_ms": 8123, "cleanup": "complete", "engine": "29.0.0"}}
```

`outcome` is `passed`, `failed`, `unhealthy`, `timeout`, `start_failed` or `disk_budget`; `reason` says which
service or step. A refusal is `{"ok": false, "error": {"code", "message", "reason"}}` with 400, 403, 429, 503, 504 or
502. Logs and outputs are text that the test's containers wrote: untrusted.

## 3. How it is secure

Threat model: the compose document and the check are written by a model or a stranger and are hostile by assumption;
so are the images they name. The assets are the volunteer's files, their Docker engine (root on the machine), their
LAN and their other containers. Trust boundaries: gateway to node (signed envelope), node to broker (Unix socket,
signature checked again), broker to engine (the socket), test stack to everything else (the engine's isolation).

| Threat | Control | Standard |
|---|---|---|
| A compromised or buggy node starts something the gateway did not sign | the broker verifies the gateway's Ed25519 signature itself, with its own replay cache; it accepts only `compose_up_test` | CWE-345, CWE-294; NIST SC-8, SI-7 |
| The document mounts host files or the engine socket, runs privileged, takes devices or host namespaces | the allow-list runs again in the broker, and the plan maps only known fields; the container body is written by the broker with fixed values | CWE-22, CWE-250, CWE-284; CIS Docker 5.3, 5.4, 5.5, 5.10-5.12, 5.25, 5.31; NIST AC-6, CM-7 |
| The stack reaches the LAN, the host, the node or the internet | internal networks with `inhibit_ipv4`, inspected after creation (no host address, else the test stops and the network is removed); no port, no host network; tested from inside: host addresses, a public address and DNS unreachable | NIST SC-7; CWE-918; CIS Docker 5.9, 5.13 |
| DNS out of an internal network | engines older than 26.0 run no test: CVE-2024-29018 (GHSA-mq39-4gv4-mvpx, CVSS 3.1 5.9 `AV:N/AC:H/PR:N/UI:N/S:U/C:H/I:N/A:N`; fixed in 23.0.11, 25.0.5 and 26.0.0; checked on OSV 2026-11-12) | NIST SI-2, SC-7 |
| An image that exists only on this machine runs under a public name, or a tag moves between pull and start | images pulled from allow-listed registries, checked for a digest of the named repository, run by image ID | CWE-494; SLSA |
| The broker sends the volunteer's registry credentials | pulls are anonymous: no `X-Registry-Auth` | CWE-522 |
| The test fills the disk or memory, or never ends | tmpfs volumes and mounts with a size; written-bytes watchdog; image, memory, CPU, process and service budgets; a time limit for the whole test; one test at a time | CWE-400, CWE-770 |
| A test leaves containers, networks or volumes behind | clean-up by label in a fresh context whatever happened; a sweep at broker start; the label cannot be set by a document (labels are not on the allow-list) | CWE-404, CWE-459 |
| The broker itself is attacked through a bug | no network at all (it refuses to start with an interface but loopback), non-root UID 10007, no capabilities, read-only root, static binary on `scratch`, 128 MB and 64 processes; request body at most 512 KiB, header and read timeouts | NIST SC-7, SC-39; CWE-250; CIS Docker 4.1, 5.12 |
| Error text or logs leak the document or a secret in it | fixed codes and sentences only; the node passes on only known codes; the log line has the request id, counts, outcome and duration | CWE-209, CWE-532, CWE-117 |
| Another local user or container talks to the broker | the socket is in a tmpfs volume owned by the broker (`mode 0750`, group 10001) and the socket itself is 0660: only the node's group can open it; and still nothing runs without a gateway signature | NIST AC-3, AC-6 |

**Accepted risk: the engine socket.** Whoever controls the Docker socket is root on the machine (CIS Docker 5.31).
The broker holds it because something must ask the engine to start the test, and the design keeps that to one small,
networkless program that runs only what the gateway signed and checks itself. A `:ro` mount would not help (it does
not stop API calls). A volunteer who wants less risk points `P2P_DOCKER_SOCKET` at a **rootless** Docker engine's
socket. Recorded in [SECURITY-LOG.md](../SECURITY-LOG.md) (2026-11-12, "compose broker").

This page describes the controls that are applied; it is not a compliance claim, which needs an assessment.

## 4. How to use it

On a Linux volunteer machine with Docker 26.0 or later (the setup flag `--docker-tests` comes with the gateway
tool; until then the steps are by hand):

```sh
cd deploy/volunteer
./setup.sh --no-start            # as usual, with your own options
docker build -f ../Dockerfile.compose-broker -t p2p-ai/compose-broker:dev ../..
# The group of the engine socket, read inside a throw-away container (on Docker Desktop it exists only in its VM):
gid=$(docker run --rm --network none --user 10007:10007 -v /var/run/docker.sock:/var/run/docker.sock \
  p2p-ai/compose-broker:dev --socket-gid)
# Add the overlay and the profile to .env:
sed -i -e '/^COMPOSE_FILE=/s/$/:compose.docker-tests.yml/' -e '/^COMPOSE_PROFILES=/s/$/,docker-tests/' .env
printf 'P2P_DOCKER_SOCKET_GID=%s\n' "$gid" >> .env
docker compose up -d --wait
docker compose logs compose-broker | grep 'serving on'   # "... network none, registries docker.io,..."
```

To turn it off, remove `compose.docker-tests.yml` from `COMPOSE_FILE` and `docker-tests` from `COMPOSE_PROFILES`,
then `docker compose up -d --remove-orphans`. Every setting: [configuration/volunteer-compose.md](../configuration/volunteer-compose.md).

The command the gateway will send (for tests by hand, see the integration tests in `internal/composebroker/`):

```json
{"type": "compose_up_test", "command_id": "c1",
 "compose_up_test": {"request_id": "ct_0123456789abcdef", "timeout_s": 120,
   "compose": {"services": {"app": {"image": "busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec",
                                     "command": ["sh", "-c", "echo ok"]}}},
   "check": {"service": "app"}}}
```

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Go standard library | Go 1.27.4 (repo pin) | everything: HTTP over a Unix socket, JSON, Ed25519 | `govulncheck` runs with the PC batches; no new module was added |
| `go.yaml.in/yaml/v3` | v3.0.6, already in the gateway | not used by the broker: the broker receives JSON only | see [compose-lab.md](compose-lab.md) |
| `golang` build image | `1.27.4-alpine`, pinned by digest in `deploy/Dockerfile.compose-broker` | builds the static binary; the final image is `scratch` | same pin as the other Go images (`scripts/check-dockerfile-pins.py`) |
| Docker Engine (the volunteer's) | 26.0 or later, Linux containers, API 1.41-1.47 | runs the tests | CVE-2024-29018 below 26.0 (checked on OSV 2026-11-12); the volunteer keeps their engine patched |

## 6. Limitations and known risks

- **Shared kernel.** A test container is as isolated as any hardened container on the volunteer's kernel: a kernel or
  runtime escape would reach the machine. Rootless Docker or a VM lowers that; the Windows 11 VM release is planned.
- **The engine socket** is root on the machine (accepted risk above). Rootless Docker is the safer choice.
- **Disk between checks.** The watchdog measures every 5 s, so a container can write more than the budget for a few
  seconds before the test stops; the image budget is checked after the pull, so an image over it is downloaded, then
  refused and removed.
- **Tags move local tags.** A test that names `image:tag` pulls it, which updates that tag on the volunteer's engine
  (an image already there is kept afterwards; only images new to the engine are removed).
- **Docker Hub rate limits** anonymous pulls; pin images by digest so an image already present is not pulled again,
  or use `quay.io`, `ghcr.io` or `registry.access.redhat.com`.
- **Only the sanitized subset runs**: no builds, no bind mounts, no published ports, no labels (see
  [files/compose-allowlist.md](../files/compose-allowlist.md)).
- **Docker Desktop** (Windows, macOS): the socket's group exists only inside its VM, hence `--socket-gid`; tested on
  the PC next. macOS is not tested (deferred).
- **No end-to-end test yet** through a gateway: the gateway tool is the next change.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| The broker exits with "the broker has a network interface" | It was started with a network. Keep `network_mode: none` (the overlay sets it). |
| The broker exits with "refusing to run as root" | Do not set `user: root`; the overlay runs it as 10007 with the socket's group. |
| `compose up` says "Set P2P_DOCKER_SOCKET_GID" | Read the group with `p2pcompose --socket-gid` (section 4) and add it to `.env`. |
| `unavailable` / `engine` | The engine is older than 26.0, not Linux containers, or not reachable: `docker version`. |
| The node answers `compose_tests_disabled` | `P2P_NODE_COMPOSE_SOCKET` is not set: the overlay is not in `COMPOSE_FILE`. |
| The node answers `unavailable` ("not isolated") | The broker reports a network (`P2P_COMPOSE_ALLOW_NETWORK=1`) or its engine is not usable. |
| `pull_failed` / `rate_limited` | Docker Hub's anonymous limit. Pin by digest, or use another registry. |
| `refused` / `image_origin` | The image exists only on this machine (built or tagged here). Name an image from a registry. |
| `refused` / `network_unsafe` | The engine made a network with a host address: an old engine, or one with changed defaults. Update Docker. |
| `cleanup: partial` | Something could not be removed; it is removed at the next broker start, or by hand with `docker ps -a --filter label=io.p2p-ai.compose-test`. |

## 8. Test evidence

| Run | What | Result |
|---|---|---|
| [2026-11-12_145113Z_compose-broker_4fbdeb6](../../HistoryTest/runs/2026-11-12_145113Z_compose-broker_4fbdeb6/RUN.md) | Cloud, commit `4fbdeb6`: the whole Go gateway suite with the race detector, with the idempotent allow-list (`TestSanitizeComposeIdempotent`) | pass (4 packages) |
| [2026-11-12_145354Z_compose-broker_4fbdeb6](../../HistoryTest/runs/2026-11-12_145354Z_compose-broker_4fbdeb6/RUN.md) | Cloud: `go vet` and the whole Go node module with the race detector: broker unit tests (image names, plan refusals, hostile documents, request parsing, envelopes, fail-closed runner paths against a fake engine, the policy copy equals the gateway's) and the node's forwarding (envelope unchanged, deny by default, mode and origin first, a broker with a network or without a usable engine refused, one at a time, known codes only) | pass (5 packages) |
| [2026-11-12_145444Z_compose-broker_4fbdeb6](../../HistoryTest/runs/2026-11-12_145444Z_compose-broker_4fbdeb6/RUN.md) | Cloud, real Docker 29.9.2: a stack with a healthcheck and a dependency passes an exec check; host addresses, a public address and DNS unreachable from inside; no capabilities, no-new-privileges; tmpfs volumes; failed, unhealthy, timeout and disk budget outcomes; pull by tag from quay.io; sweep; nothing left | pass (5 tests) |
| [2026-11-12_145515Z_compose-broker_4fbdeb6](../../HistoryTest/runs/2026-11-12_145515Z_compose-broker_4fbdeb6/RUN.md) | Cloud: the broker image as a hardened container (no network, read-only, no capabilities, UID 10007): reports network none, a signed test passes through its socket, another key is refused | pass |
| [2026-11-12_145518Z_compose-broker_4fbdeb6](../../HistoryTest/runs/2026-11-12_145518Z_compose-broker_4fbdeb6/RUN.md) | Cloud: the volunteer stack with the overlay, first try | **invalid**: stopped at the image build (the cloud proxy is not trusted inside `docker build`) |
| [2026-11-12_145625Z_compose-broker_4fbdeb6](../../HistoryTest/runs/2026-11-12_145625Z_compose-broker_4fbdeb6/RUN.md) | Cloud: the same, images built from the commit with vendored modules | **invalid**: one wrong check in the scratch script (the node has no healthcheck); everything else passed |
| [2026-11-12_145858Z_compose-broker_4fbdeb6](../../HistoryTest/runs/2026-11-12_145858Z_compose-broker_4fbdeb6/RUN.md) | Cloud: the volunteer stack with its own gateway, the mock Ollama and the overlay: broker settings (network none, read-only, no capabilities, 10007:10001, the socket's group from `--socket-gid`), the node registers and has its socket setting, the node's UID reaches the broker and another UID does not, hardening checks static 56/0 and running 35/0, nothing left | pass |
| [2026-11-12_145521Z_compose-broker_4fbdeb6](../../HistoryTest/runs/2026-11-12_145521Z_compose-broker_4fbdeb6/RUN.md) | Cloud: `test_compose_hardening_check.py` (the socket only for the isolated broker), `test_node_entrypoint.py` (`P2P_NODE_COMPOSE_SOCKET`), `test_shell_regex_bounds.py` | pass (14, 10, 3 tests) |
| [2026-11-12_150352Z_compose-broker_9b547cd](../../HistoryTest/runs/2026-11-12_150352Z_compose-broker_9b547cd/RUN.md) | Cloud, after merging main: both Go modules build, gateway compose tests, broker and node packages, docs bundle and API docs checks | pass |
| [2026-11-12_150747Z_compose-broker_7a8374d](../../HistoryTest/runs/2026-11-12_150747Z_compose-broker_7a8374d/RUN.md) | Cloud: the isolation test with extra probe addresses (`P2P_COMPOSE_IT_PROBE_URLS`: the metadata address and a documentation address) | pass (the log printed a pointer for the exit code; fixed next) |
| [2026-11-12_150811Z_compose-broker_0d0e342](../../HistoryTest/runs/2026-11-12_150811Z_compose-broker_0d0e342/RUN.md) | Cloud: broker unit tests and every engine test with the extra probes | pass (5 engine tests) |

Not yet shown: the path through a real gateway (next change), Docker Desktop on the PC, and a rootless engine.
