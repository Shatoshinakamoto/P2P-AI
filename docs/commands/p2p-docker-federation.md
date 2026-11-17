# Federation Docker test (`scripts/p2p.py docker-federation`)

## Purpose
Checks the gateway of gateways end to end (platform roadmap phase 7c): a federation hub and two member gateways, each member with its own node and provider Ollama, as two networks run by different operators would join a hub.

```mermaid
flowchart LR
  I[fed-init] -- "CA, hub certificate" --> T[(hub_tls, fed_ca)]
  S[fed-setup / smoke-fed] -- "admin key over verified HTTPS" --> H[hub :8080 API]
  A["gateway (member A)<br/>nodes trusted"] -- "HTTPS 8443, token" --> H
  B["gateway-b (member B)<br/>nodes public"] -- "HTTPS 8443, token" --> H
  A --> NA[node] --> MA[(mock-ollama)]
  B --> NB[node-b] --> MB[(mock-ollama-b)]
  S -. "GET /mock/stats" .-> MA
  S -. "GET /mock/stats" .-> MB
```

It answers these questions:
* Does the hub speak only verified HTTPS, and does a member need a token the admin issued?
* Does a member that joined but is not yet approved get no work at all?
* Is a member's routing entry built from its nodes' real level (effective trust), not from the level the admin typed?
* Does a request go only to a member that offers the model at the level the request needs, and do non-plain requests (tools, files) stay at the hub?
* Does a revoked member leave routing at once, and do approvals and the revocation survive a hub restart?

The Ollamas are the test-only mock (`deploy/mock_ollama.py`), so the test needs no model download and runs in a few minutes. Each mock counts the generations it served per model (`GET /mock/stats`), so the smoke knows which member served each request without trusting the hub's own answer.

Files:
* `deploy/compose.federation.yml`, an overlay on `deploy/compose.yml` that adds `fed-init`, `hub`, `fed-setup`, `mock-ollama-b`, `gateway-b`, `node-b` and `smoke-fed` and turns `compose.yml`'s `gateway` into member A ([configuration/compose-federation.md](../configuration/compose-federation.md));
* `deploy/fed_init.py`, the run's throw-away CA and the hub's TLS certificate;
* `deploy/smoke_federation.py`, the checks, run once per phase inside the compose network;
* `scripts/p2p.py`, function `docker_federation`, the runner described here;
* the hub itself: [features/federation-hub.md](../features/federation-hub.md), [federation-hub.md](federation-hub.md); the member: [features/federation-member.md](../features/federation-member.md).

## Synopsis
```
python scripts/p2p.py docker-federation [--node-lang LANG] [--no-build] [--via-reach] [--keep] [--report FILE] [--logs DIR]
bash scripts/p2p.sh docker-federation [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]     # Linux/macOS wrapper
```

## Privileges
* Needs a user who can run Docker: on Linux, membership in the `docker` group (root-equivalent), or rootless Docker or Podman.
* Every container keeps the hardening of `deploy/compose.yml`: a non-root UID, all capabilities dropped, `no-new-privileges`, a read-only root filesystem, a tmpfs `/tmp`, and memory, CPU and process limits. `scripts/compose-hardening-check.py -f deploy/compose.yml -f deploy/compose.federation.yml --profile test-fed --placeholders` checks every service.
* No internet access is needed once the images are built. The build fetches the pinned base images and hash-pinned packages, like `docker-node`.

## Options

| Option | Type | Default | Allowed values | What it does and its security effect |
|---|---|---|---|---|
| `--node-lang` | string | `python` | `python`, `go`, `rust`, `typescript`, `cpp` | Node implementation of both members' nodes (`deploy/Dockerfile.node.<lang>`, image `p2p-ai/node:<lang>`). Allow-listed because it becomes part of a Dockerfile path and an image tag (CWE-22, CWE-73). |
| `--no-build` | flag | off | | Skip `docker compose build` and use the `p2p-ai/gateway:dev`, `p2p-ai/node:dev` and `p2p-ai/node:<lang>` images already on the host. The gateway image must contain the `federation-hub` binary (it does since this test was added). The report records `build: false`. |
| `--via-reach` | flag | off | | ADR-026 phase 3: add `deploy/compose.federation-reach.yml` ([compose-federation-reach.md](../configuration/compose-federation-reach.md)). The hub sits behind one NAT and both members behind another, and the members reach the hub only through a relay. See [Through a relay](#through-a-relay---via-reach). Builds the `p2p-ai/reach`, `p2p-ai/egress` and `p2p-ai/punch-test` images too. The routers and namespace holders get `NET_ADMIN` inside their own network namespaces (TEST ONLY). |
| `--keep` | flag | off | | Leave the containers, volumes and the private env file in place. The env file holds every secret of the run (see below). The runner prints its path and the exact `down` command. |
| `--report` | file path | none | a file in an existing directory, not a symbolic link | Write a JSON test report: commit, host, Docker, every step with its exit code and time, the project name, `backend: mock`. The secrets and the env file path are redacted. See [p2p-test-report.md](p2p-test-report.md). |
| `--logs` | directory path | none | a directory, not a symbolic link | Save every container log of the run to `DIR/<project>.log` before cleanup, secrets redacted, owner-only. See [p2p-test-report.md](p2p-test-report.md). |
| `--help`, `-h` | flag | | | Print usage and exit 0. |

### Environment variables
The runner removes these from the environment it gives Docker, so an ambient value cannot change or leak into the run: `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY`, `GATEWAY_NODE_REQUIRE_APPROVAL`, `GATEWAY_EXEC`, `NODE_LANG`, `P2P_MODEL`, `P2P_MODEL_B`, `P2P_NODE_RAM_GB`, `P2P_NODE_MAX_CPU_UTIL_PCT`, `FED_HUB_KEY`, `FED_HUB_ADMIN_KEY`, `FED_HUB_SIGNING_KEY`, `FED_B_ADMIN_KEY`, `FED_B_ENROLL_TOKEN`, `FED_B_SIGNING_KEY`, `COMPOSE_FILE`, `COMPOSE_PROFILES`, `COMPOSE_ENV_FILES` and `COMPOSE_PROJECT_NAME`. It then sets `NODE_LANG` from `--node-lang`, `GATEWAY_NODE_REQUIRE_APPROVAL=false` and `GATEWAY_EXEC=off`.

The per-run env file holds eight random secrets (32 bytes each from `secrets`): member A's `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN` and `GATEWAY_SIGNING_KEY`; the hub's `FED_HUB_ADMIN_KEY` and `FED_HUB_SIGNING_KEY`; member B's `FED_B_ADMIN_KEY`, `FED_B_ENROLL_TOKEN` and `FED_B_SIGNING_KEY`. After `fed-setup` the runner appends `FED_HUB_KEY=<64 hex>`, the hub's public command key, which is public information.

`deploy/smoke_federation.py` reads these inside the `fed-setup` and `smoke-fed` containers; `deploy/compose.federation.yml` and the runner set them:

| Variable | Default | Allowed values | Meaning |
|---|---|---|---|
| `SMOKE_PHASE` | none (required) | `setup`, `pending`, `routed`, `revoke`, `restart` | The phase to check. Anything else exits 2. |
| `SMOKE_HUB`, `SMOKE_HUB_MEMBER` | `https://hub:8080`, `https://hub:8443` | `https://` with a host only (no user info, path, query or fragment) | The hub's API and member listener. `http://` is refused: the smoke never talks to the hub in the clear. |
| `SMOKE_CA_FILE` | `/fedca/ca.pem` | an absolute path to an existing file | The run's CA certificate; every TLS connection is verified against it, hostname included. |
| `FED_HUB_ADMIN_KEY` | none (required) | at least 16 characters | The hub's admin key, from the env file. Sent only as a bearer header. |
| `SMOKE_TOKEN_A_DIR`, `SMOKE_TOKEN_B_DIR` | `/data`, `/pub` (phase `setup` only) | absolute existing directories | Where the member tokens are written, one per member volume, as `<dir>/token` with mode 0600. An existing file is refused. |
| `SMOKE_MEMBER_A`, `SMOKE_MEMBER_B` | `http://gateway:8080`, `http://gateway-b:8080` | `http://` or `https://` with a host only | The members' APIs on the private network (their federation status). |
| `GATEWAY_ADMIN_KEY`, `FED_B_ADMIN_KEY` | none (required) | at least 16 characters | Member A's and member B's admin keys, from the env file. |
| `SMOKE_MODEL`, `SMOKE_MODEL_B` | `mock-model:1b`, `mock-model-b:1b` | `[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}`, and the two must differ | Model A (member A's node) and model B (member B's node). |
| `SMOKE_MOCK_A_URL`, `SMOKE_MOCK_B_URL` | `http://mock-ollama:11434`, `http://mock-ollama-b:11434` | `http://` with a host only | The two mocks' counters. |

`deploy/fed_init.py` reads `FED_INIT_OUT` (default `/data`) and `FED_INIT_CA` (default `/pub`): absolute existing directories for the hub's key and certificate and for the CA certificate. The optional `FED_INIT_SITE_OUT` and `FED_INIT_DIRECTORY_OUT` (set only by `deploy/compose.hub-site.yml`, [p2p-docker-hub-site.md](p2p-docker-hub-site.md)) add the site's key and certificate for the name `site` and the directory's for `directory`.

### Exit codes
* `0`: every phase passed. A failed cleanup does not change the exit code; it prints a warning and keeps the env file (see Troubleshooting).
* `1`: a check failed, or `fed-setup` did not print exactly one valid `FED_HUB_KEY` line, or `fed-init` found files from an earlier run.
* `2`: a bad option, an invalid `SMOKE_*` or `FED_INIT_*` value, or a passing run whose `--report` could not be written.
* Anything else: the exit code of the first failing Docker step.

### Output
`fed-init` prints `fed-init: ok`. Each smoke phase prints one `PASS <check>` or `FAIL <check>` line per check (a failing check adds a short detail) and `N/M checks passed`. Phase `setup` also prints `FED_HUB_KEY=<64 hex>`. No secret is ever printed.

## What it does, in order
1. **Per-run project and secrets.** A random project name (`p2p-ai-fed-<12 hex>`) and the eight secrets above in an owner-only temporary env file (`secure_temp_file`, an ACL on Windows). No secret is put on a command line.
2. **`docker compose config --quiet`**, then **`build`** unless `--no-build`.
3. **`run fed-init`.** A P-256 CA whose private key exists only in this process's memory and is never written; the hub's P-256 certificate for the single name `hub` (serverAuth, two days); the key is written 0600 on the `hub_tls` volume, the certificates 0644, and existing files are refused.
4. **`up hub`.** The hub starts with `federation-hub`, HTTPS on 8080 (API) and 8443 (member listener), its command key and members file created owner-only on `hub_data`.
5. **`run fed-setup`** (phase `setup`): the hub answers over verified HTTPS and not over plain HTTP; admin routes refuse a missing or wrong key; the member listener's identity matches the admin view; a hello with an unknown token is 401; two tokens are issued and listed without their values; each token is written 0600 into its member's volume. Prints the hub's key. The runner accepts exactly one line of exactly 64 lowercase hex and stops with exit 1 otherwise, then appends `FED_HUB_KEY` to the env file.
6. **`up --wait`**: both members, their nodes and mocks. Each member reads its token file and the CA file, creates its own identity key and connects to the hub.
7. **Phase `pending`.** Both members are connected and pending with distinct ids and tokens; neither has a routing entry; model A through the hub is 503 and no member Ollama served anything. The admin approves both at level `trusted`; an unknown member is 404; level `private` is 400.
8. **Phase `routed`.** Member A has one `trusted` entry, member B one `public` entry (its nodes are public, so the hub lowers the level: effective trust), and nothing else. With `X-P2P-Trust: trusted`, three requests for model A are all answered by member A's Ollama, and a streamed request ends with `[DONE]`. Three requests for model B at level public are all answered by member B's Ollama. Model B at level `trusted` is 503 and never reaches B. A request with `tools` is refused and reaches no member. Both members' `completed` counters grew.
9. **Phase `revoke`.** The admin revokes member B: its entry leaves routing, model B is 503 with B's Ollama unused, model A still works, B's link leaves the `connected` state, and the hub lists B as `revoked` and A as `approved`.
10. **`restart hub`**, then **phase `restart`.** Member A is routed again with its approval kept from the members file; B stays revoked and gets no work.
11. **Cleanup** (in a `finally` block, so it also runs after a failure):
    * logs are saved if `--logs` was given;
    * `down --volumes --remove-orphans` removes the containers, the network and the per-run volumes, including the CA, the hub's TLS and command keys, the members file, both tokens and both member identity keys;
    * the env file is deleted only if `down` succeeded. Otherwise it is kept, because it is the only way to tear the project down, and the runner prints the command.

Every phase that sends requests creates its own user key on the hub and revokes it at the end. Every smoke run is `run --rm --no-deps`, so starting the smoke cannot start a service the runner did not.

## Examples
Basic run:
```
python scripts/p2p.py docker-federation
```
Go nodes, with a report and the logs:
```
python scripts/p2p.py docker-federation --node-lang go --report out/fed-go.json --logs out/
```
Keep the stack to look at the hub's admin view (the hub speaks HTTPS with the run's CA, so read it from inside the network):
```
python scripts/p2p.py docker-federation --keep
docker compose -p p2p-ai-fed-<hex> -f deploy/compose.yml -f deploy/compose.federation.yml --env-file <printed path> logs hub
docker compose -p p2p-ai-fed-<hex> -f deploy/compose.yml -f deploy/compose.federation.yml --env-file <printed path> \
  --profile test-fed down --volumes --remove-orphans
```

## How it is secure
* **HTTPS only to the hub, always verified.** The hub's member listener has no plaintext mode, and this test gives its API TLS too. `fed_init.py` issues the certificate from a CA whose key is never written, limited to path length 0, and the leaf is valid for the one name `hub` and for server authentication only, for two days (CWE-295, CWE-297, CWE-298, NIST SC-8, SC-17). The members verify with `GATEWAY_FEDERATION_CA_FILE`; the smoke with `ssl.create_default_context(cafile=...)`, TLS 1.2 minimum. Nothing disables verification.
* **No host port.** The overlay resets member A's published port and publishes none for the hub or member B, so the test cannot collide with or reach a stack already on the host.
* **Secrets per run, never printed.** Eight random secrets in an owner-only env file; `REDACT` removes them and the file path from the report and the saved logs (CWE-532). Member tokens are created with `O_EXCL|O_NOFOLLOW` and mode 0600 inside the member's own volume, which only that member and `fed-setup` mount (CWE-732, CWE-59, NIST AC-6). The hub stores tokens as SHA-256 digests and lists them without values; the smoke checks that.
* **Only the hub's public key crosses from a container to the runner,** and only after a strict 64-hex check, so container output can never add a line or variable to the env file (CWE-20, CWE-93).
* **Validated inputs (CWE-20).** The node language, the phase, URLs (scheme allow-list, host only), directories (absolute, no `..`), model names and the admin keys' minimum length are checked before use. Every Docker call is an argument list (no shell, CWE-78).
* **Fail-closed federation is asserted, not assumed** (NIST SP 800-53 AC-3, AC-4, SC-7, SI-10 as a test): pending and revoked members get no work; a request never reaches a member below its required level; a request with tools never leaves the hub; the hub records effective trust, not the typed level.
* **The hub has no execution and no nodes.** `federation-hub` refuses `GATEWAY_EXEC` other than `off`; `GATEWAY_P2P_ONLY` leaves it without an Ollama; only approved members serve its clients.
* **The members speak plain HTTP to their own nodes and the smoke (INSECURE — DEV ONLY),** inside the compose network only, as in `deploy/compose.yml`. Real deployments use TLS ([P2P-AI-Gateways/docs/TLS.md](../../P2P-AI-Gateways/docs/TLS.md)).

## Through a relay (`--via-reach`)

ADR-026 phase 3 ([nat-traversal-design.md](../features/nat-traversal-design.md#48-the-gateway-of-gateways-hub-and-hubs-behind-nat)): the same five phases, with the hub at home behind NAT and no port forwarded.

```mermaid
flowchart LR
  subgraph B["members' LAN (NAT B)"]
    GA[gateway] -->|CONNECT| RE[reach-egress]
    GB[gateway-b] -->|CONNECT| RE
  end
  RE -->|TLS| R[(relay)]
  subgraph A["hub's LAN (NAT A)"]
    HR[hub-reach: p2preach serve] --> H[hub :8443]
  end
  HR -->|TLS tunnel, outbound| R
  RE -. "QUIC after a punch" .- HR
```

Extra steps, before step 3: **`run reach-keygen`** makes the hub's reach key (no network, owner-only, its own volume) and prints its id. The runner accepts exactly one line of exactly 40 lowercase hex, optionally followed by the matching relay name, and stops with exit 1 otherwise. It appends `FED_HUB_REACH_ID` to the env file. **`run reach-tls-init`** makes the relay's throw-away certificate. **`fed-init`** then adds `DNS:<id>.reach.p2p-ai.invalid` to the hub's certificate. Step 4 also starts the relay, both routers, the namespace holders, the hub's agent and the members' sidecar. The members use `GATEWAY_FEDERATION_URL=https://<id>.reach.p2p-ai.invalid:8443` and `GATEWAY_FEDERATION_PROXY=http://reach-egress:3128`.

After the `restart` phase (the hub restart closes the open links, so the relay logs them), four more checks run:

* the relay saw the hub's agent register;
* the sidecar carried a link to the hub's relay name;
* the relay carried a finished member link to the hub;
* no address of the test networks is in the logs of the relay, the agents or the member gateways. The hub's own request log is left out: it records each client's address by design (audit, NIST AU-3), and its clients here are the operator's tools on its LAN.

The runner also prints whether a hole punch moved later links onto QUIC (expected with these cone NATs). That line is informational only: the relay path is what must work.

Members are on the stack's `p2p` network only, which has no route to the hub's LAN or the "internet" network, so the relay (or a punched path) is the only way to the hub.

## Verification (2026-11-09)
* Docker in the cloud Linux container (Docker 29.9.2), images built offline from the repository's Dockerfiles with the same pinned base digests, `--no-build`:
  * Python nodes: all five phases pass, 13/13, 12/12, 13/13, 8/8 and 6/6 (52 checks). Cleanup left no containers, volumes or env file.
  * Go nodes, `--keep`: the same 52 checks pass; `scripts/compose-hardening-check.py --running <project>`: 49 passed, 0 failed. On the hub's volumes: `federation-hub.key`, `federation-members.json` and `hub.key` are 0600, `hub.crt` and `federation-hub.pub` 0644; each member's `token` is 0600.
  * As a negative check, phase `routed` run again after `revoke` fails exactly the four checks that need member B (its entry, its effective-trust record, model B's answers, its counter) and passes the other nine.
* Static: `compose-hardening-check.py -f deploy/compose.yml -f deploy/compose.federation.yml --profile test-fed --placeholders`: 140 passed, 0 failed.
* `scripts/test_p2p_runner.py` (`DockerFederationTests`): the step order and the key hand-over into the env file; a bad, upper-case, short, repeated or missing key line stops the test before the members start and still cleans up; a failing phase is returned and cleanup still runs; `--no-build`; no secret on a command line.

## Limitations
* One Docker host and mock Ollamas. It checks enrollment, approval, trust, routing, revocation and persistence, not model quality or the hub under load.
* Every member runs one node and one model. Model A and model B are each offered by one member, so there is no failover between members here (the two-node test covers failover inside one network).
* The hub's answer re-validation (content size, token caps) is covered by the Go tests (`TestFederationHubHostileResults`), not by this test, which has only honest members.
* The restart phase restarts the hub only. A member restart (same identity key, same approval) is covered by `TestFederationHub*` and the member's own tests.
* Only the Python and Go nodes have run this test in Docker so far. The other languages share the attach protocol, and `--node-lang` selects them.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `fed-init: refusing to overwrite existing files` (exit 1) | The `hub_tls` or `fed_ca` volume still holds files from a kept run. Use a fresh project (the runner always does) or `down --volumes` the old one. |
| `fed-setup` loops on `hub admin answers over HTTPS` then fails | The hub did not start. Read `logs hub`: the usual causes are a refused setting (`GATEWAY_FEDERATION_HUB needs ...`) or a certificate the hub cannot read (it must be 0600 and owned by UID 10001). |
| `ERROR: fed-setup did not print exactly one FED_HUB_KEY line` | Phase `setup` failed before printing the key, or printed something else. Fix the failure it reports. |
| `up --wait` fails for `gateway` or `gateway-b` | A member refused its federation settings. `logs gateway-b`: an empty `GATEWAY_FEDERATION_HUB_KEYS` means the key never reached the env file; `federation token file must ...` means the token file is missing or not 0600. |
| `FAIL the hub lists both members as connected and pending` | A member could not reach the hub: wrong CA (`x509` errors in the member log), a token the hub does not know, or the hub id changed (`GATEWAY_ID` must stay `fed-hub-1`). |
| `FAIL A has one trusted entry, B one public entry` | Member B's nodes are not public (`GATEWAY_NODE_TRUST: public` in the overlay), or a node has not attached yet. Read `logs node-b`. |
| `FAIL model B at level trusted is refused (503) and never reaches member B` with 200 answers | The hub routed a trusted request to a public entry: a trust bug, fail-open. Treat it as a defect. |
| `FAIL after the hub restart A is routed again with its approval kept` | The hub lost its members file (`hub_data` volume removed) or A could not reconnect within 120 s. Read `logs hub` and `logs gateway`. |
| `WARNING: Docker cleanup failed; private env file retained` | Run the printed `down` command, then delete the env file. Never use a broad `docker volume prune` for test cleanup. |
| The images are old after `--no-build` | `--no-build` uses whatever `p2p-ai/*` images the host has. Run without it, or run `docker-node` first. An old gateway image has no `federation-hub` binary and the hub exits at once. |
