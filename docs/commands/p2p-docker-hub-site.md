# Federation Hub site Docker test (`scripts/p2p.py docker-hub-site`)

## Purpose
Checks **hub mode** end to end (platform roadmap slice 7j, [features/federation-design.md](../features/federation-design.md) section 9): the Go Federation Hub, two member gateways that each have a node and a provider Ollama, and the **Federation Hub site** (the decentralized gateway serving the decentralized web app, image `p2p-ai/site:dev` from `deploy/Dockerfile.site`) and the discovery directory (`p2p-ai/directory:dev` from `deploy/Dockerfile.directory`) in one Compose project. The site reaches the hub only through the narrow links of federation-design 9.2, and advertises itself in the directory.

```mermaid
flowchart LR
  I[fed-init] -- "CA, hub and site certificates" --> T[(hub_tls, site_tls, fed_ca)]
  SS[site-setup] -- "hub admin key: makes monitor + user keys" --> H[hub :8080 API]
  SS -- "four 0600 key files" --> K[(site_keys)]
  SM[smoke-site] -- "HTTPS, verified for 'site'" --> S["site :8080<br/>(p2p-ai/site:dev)"]
  S -- "monitor key: GET members, clusters, placement" --> H
  S -- "hub admin key (test only): clusters" --> H
  S -- "user key + X-P2P-Project pseudonym: project chats" --> H
  A["gateway (member A)"] -- "HTTPS 8443" --> H
  B["gateway-b (member B)"] -- "HTTPS 8443" --> H
  A --> NA[node] --> MA[(mock-ollama)]
  B --> NB[node-b] --> MB[(mock-ollama-b)]
  SM -. "GET /mock/stats" .-> MA
  S -- "signed advertisement, HTTPS" --> D["directory :8787<br/>(p2p-ai/directory:dev)"]
  SM -- "HTTPS, verified for 'directory'" --> D
```

It answers these questions:
* Does the site serve HTTPS with its own certificate, and does it verify the hub with the run's CA?
* Does the site's hub view (monitor key) list the members with the nested-hub facts (`kind`, `gateways`, `depth`), the hub's placement summary and its clusters, and does the what-if view answer?
* Does a cluster made, and a member moved, through the site's web admin reach the hub?
* Is a project chat sent through the site answered by the hub's pool (a member's Ollama), and does the hub count the project without ever showing which project sent it?
* Can the monitor key only read?
* Does the site publish a signed advertisement to the directory over verified HTTPS, and does the directory refuse a changed copy?

The federation part is the same stack as [p2p-docker-federation.md](p2p-docker-federation.md) (its `pending` and `routed` phases run here too). The Ollamas are the test-only mock, so no model download is needed.

Files:
* `deploy/compose.hub-site.yml`, an overlay on `deploy/compose.yml` + `deploy/compose.federation.yml` that adds `site-setup`, `directory`, `site` and `smoke-site` and gives `fed-init` the site's and the directory's TLS volumes ([configuration/compose-hub-site.md](../configuration/compose-hub-site.md));
* `deploy/smoke_hub_site.py`, the site checks (phases `site-setup` and `site`);
* `deploy/fed_init.py` with `FED_INIT_SITE_OUT` and `FED_INIT_DIRECTORY_OUT`, the site's and the directory's certificates from the run's CA;
* `deploy/Dockerfile.site`, the site image ([files/site-image.md](../files/site-image.md)); `deploy/Dockerfile.directory`, the directory image ([files/directory-image.md](../files/directory-image.md));
* `scripts/p2p.py`, functions `docker_hub_site` and `_federation_run`.

## Synopsis
```
python scripts/p2p.py docker-hub-site [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]
bash scripts/p2p.sh docker-hub-site [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]     # Linux/macOS wrapper
```

## Privileges
* A user who can run Docker: on Linux, membership in the `docker` group (root-equivalent), or rootless Docker or Podman.
* Every container, the site included, keeps the hardening of `deploy/compose.yml`: a non-root UID, all capabilities dropped, `no-new-privileges`, a read-only root filesystem, a tmpfs `/tmp`, memory, CPU and process limits, no host port. `scripts/compose-hardening-check.py -f deploy/compose.yml -f deploy/compose.federation.yml -f deploy/compose.hub-site.yml --profile test-fed --placeholders` checks every service.
* No internet access once the images are built.

## Options

| Option | Type | Default | Allowed values | What it does and its security effect |
|---|---|---|---|---|
| `--node-lang` | string | `python` | `python`, `go`, `rust`, `typescript`, `cpp` | Node implementation of both members' nodes. Allow-listed because it becomes part of a Dockerfile path and an image tag (CWE-22, CWE-73). |
| `--no-build` | flag | off | | Use the `p2p-ai/gateway:dev`, `p2p-ai/node:dev`, `p2p-ai/node:<lang>`, `p2p-ai/site:dev` and `p2p-ai/directory:dev` images already on the host. The node image must contain `smoke_hub_site.py` and `/site` and `/dirtls` directories owned by UID 10001 (`deploy/Dockerfile.node` since this test). The report records `build: false`. |
| `--keep` | flag | off | | Leave the containers, volumes and the private env file in place. The runner prints the env file's path and the exact `down` command. |
| `--report` | file path | none | a file in an existing directory, not a symbolic link | Write a JSON test report, secrets redacted ([p2p-test-report.md](p2p-test-report.md)). |
| `--logs` | directory path | none | a directory, not a symbolic link | Save every container log to `DIR/<project>.log` before cleanup, secrets redacted, owner-only. |
| `--help`, `-h` | flag | | | Print usage and exit 0. |

### Environment variables
The runner drops the same ambient variables as `docker-federation`, plus `SITE_ADMIN_KEY`, so nothing from the caller's shell changes or leaks into the run. The per-run env file holds the eight federation secrets of [p2p-docker-federation.md](p2p-docker-federation.md) plus `SITE_ADMIN_KEY` (32 random bytes from `secrets`), the site's own admin key. After `fed-setup` the runner appends the hub's public command key `FED_HUB_KEY`.

`deploy/smoke_hub_site.py` reads, inside the `site-setup` and `smoke-site` containers:

| Variable | Default | Allowed values | Meaning |
|---|---|---|---|
| `SMOKE_PHASE` | none (required) | `site-setup`, `site` | The phase. Anything else exits 2. |
| `SMOKE_HUB` | `https://hub:8080` | `https://` with a host only | The hub's API. |
| `SMOKE_CA_FILE` | `/fedca/ca.pem` | an absolute path to an existing file | The run's CA; every TLS connection is verified against it, hostname included. |
| `FED_HUB_ADMIN_KEY`, `SITE_ADMIN_KEY` | none (required) | at least 16 characters | The hub's and the site's admin keys, from the env file. Sent only as bearer headers or written to owner-only files. |
| `SMOKE_SITE_KEYS_DIR` | `/data` (phase `site-setup`) | an absolute existing directory | Where the four key files are written (`site-admin.key`, `hub-monitor.key`, `hub-user.key`, `hub-admin.key`), 0600, `O_EXCL|O_NOFOLLOW`. An existing file is refused. |
| `SMOKE_SITE` | `https://site:8080` (phase `site`) | `https://` with a host only | The site. |
| `SMOKE_MODEL` | `mock-model:1b` | `[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}` | Member A's model, used for the project chat. |
| `SMOKE_MOCK_A_URL` | `http://mock-ollama:11434` | `http://` with a host only | Member A's mock counters. |
| `SMOKE_DIRECTORY` | `https://directory:8787` (phase `site`) | `https://` with a host only | The discovery directory. |

`deploy/fed_init.py` also reads `FED_INIT_SITE_OUT` and `FED_INIT_DIRECTORY_OUT` (optional, absolute existing directories): when set, it writes `site.key` and `site.crt` (SAN `DNS:site`), and `directory.key` and `directory.crt` (SAN `DNS:directory`), keys 0600, serverAuth, two days, from the same in-memory CA.

### Exit codes
* `0`: every phase passed.
* `1`: a check failed, `fed-setup` did not print exactly one valid `FED_HUB_KEY` line, or `fed-init` found files from an earlier run.
* `2`: a bad option or `SMOKE_*` value, or a passing run whose `--report` could not be written.
* Anything else: the exit code of the first failing Docker step.

### Output
One `PASS <check>` or `FAIL <check>` line per check and `N/M checks passed` per phase. No secret is printed.

## What it does, in order
1. **Per-run project and secrets** (`p2p-ai-hubsite-<12 hex>`, nine secrets in an owner-only env file).
2. **`config --quiet`**, then **`build`** unless `--no-build`.
3. **`run fed-init`**: the CA (key in memory only), the hub's, the site's and the directory's certificates.
4. **`up hub`**, then **`run fed-setup`** as in `docker-federation`; the runner appends the hub key.
5. **`run site-setup`** (7 checks): the hub admin creates a `monitor` key and a pool `user` key (`min_trust` trusted); the monitor key reads the members list and gets 403 on `POST /v1/admin/federation/tokens` and `POST /v1/admin/keys`; the four key files are written 0600.
6. **`up --wait`**: the members, their nodes and mocks, the directory (its health check fetches `/healthz` over HTTPS verified for `directory`) and then the site (`/` verified for `site`). The site signs an advertisement with its own discovery key and publishes it to the directory at start and every 60 s.
7. **Phases `pending` and `routed`** of `deploy/smoke_federation.py` (25 checks): both members approved at `trusted` and routed.
8. **`run smoke-site`** (23 checks): verified HTTPS to the site; the hub has two approved members; the site's `GET /v1/admin/hub` lists both with `kind` go, one gateway and depth 0, plus placement and clusters; `GET /v1/admin/hub/what-if?projects=4` answers; a cluster made and member A moved through the site are present at the hub, then A is moved back; the site admin creates a user key and a project, and the project's chat is answered with member A's mock counter going up; the hub's placement view counts one active project, and no hub admin answer holds a 32-hex value or the project id. Then the directory: `/healthz` over verified HTTPS; the site's discovery identity (`GET /v1/admin/decentralized`); the directory lists the site's signed advertisement with `api` `https://site:8080/` and the probe URL; the site records a 200 from the directory; a copy with one field changed is 400; a non-JSON post is 415.
9. **Cleanup** in a `finally` block: logs if `--logs`, `down --volumes --remove-orphans`, then the env file is deleted (kept, with the command printed, if `down` failed).

## Examples
Basic run:
```
python scripts/p2p.py docker-hub-site
```
Use images already built, keep the logs:
```
python scripts/p2p.py docker-hub-site --no-build --logs out/
```
Keep the stack to look at the site (it speaks HTTPS with the run's CA, so read it from inside the network):
```
python scripts/p2p.py docker-hub-site --keep
docker compose -p p2p-ai-hubsite-<hex> -f deploy/compose.yml -f deploy/compose.federation.yml -f deploy/compose.hub-site.yml \
  --env-file <printed path> logs site
docker compose -p p2p-ai-hubsite-<hex> -f deploy/compose.yml -f deploy/compose.federation.yml -f deploy/compose.hub-site.yml \
  --env-file <printed path> --profile test-fed down --volumes --remove-orphans
```

## How it is secure
* **TLS everywhere, always verified.** The site serves HTTPS with its own leaf (one name, `site`, serverAuth, two days; key 0600 on its own volume, never shared with the hub) and verifies the hub with `DGW_HUB_CA_FILE`. The smoke and the health check verify the site's certificate with the run's CA (CWE-295, CWE-319, NIST SC-8, SC-17).
* **Least privilege for the site's hub access** (NIST AC-6). Reads use a `monitor` key, and the test proves it cannot write. Pool requests use a `user` key. The hub admin key is given to the site only to test the optional cluster changes; a real deployment may leave `DGW_HUB_ADMIN_KEY_FILE` out.
* **Project privacy is asserted** (NIST AC-4 as a test): the hub sees only an HMAC pseudonym of a project and must never show it, or the project id, in any admin answer.
* **Secrets per run, never printed** (CWE-798, CWE-532): nine random secrets in an owner-only env file, redacted from reports and logs; hub-made keys go into owner-only files created with `O_EXCL|O_NOFOLLOW` (CWE-732, CWE-59).
* **Operator routes only from the project network.** `DGW_ADMIN_ALLOW` is the test network's own /24 (`172.29.71.0/24`), and no host port is published.
* **Validated inputs** (CWE-20, CWE-22): the phase, URLs, directories, keys and model names are checked before use; every Docker call is an argument list (CWE-78).

## Verification (2026-11-12)
* Cloud Linux Docker, `--no-build`, Python nodes, with the directory: site-setup 7/7, pending 12/12, routed 13/13, site 23/23 (55 checks; HistoryTest `2026-11-12_153612Z_federation-hub-site_fa570cf`). The first run without the directory had 48 checks. Cleanup left no containers, volumes or env file; the saved log holds no key value. The gateway, node and Python-node images were cloud approximations (the previous images with this checkout's binaries and scripts layered on top), and the site and directory images were built from `deploy/Dockerfile.site` and `deploy/Dockerfile.directory`. A PC run with images built from the Dockerfiles is still to do.
* Static: `compose-hardening-check.py -f deploy/compose.yml -f deploy/compose.federation.yml -f deploy/compose.hub-site.yml --profile test-fed --placeholders`: 196 passed, 0 failed.
* `scripts/test_p2p_runner.py` (`DockerFederationTests`): the site steps' order, `SITE_ADMIN_KEY` in the env file and never on a command line, cleanup after a failing phase.

## Limitations
* The site advertises itself in the directory, but its admin **peer view** (`DGW_PEER_DIRECTORIES`) cannot read this directory: it refuses directories that resolve to private addresses (an SSRF control, CWE-918), and every address in a Compose network is private. A public deployment points both settings at the directory's public https URL.
* The directory's certificate comes from the run's CA, which the site trusts through `NODE_EXTRA_CA_CERTS` (test only). A real directory has a publicly trusted certificate.
* No browser is driven. The checks call the same JSON routes the web app's Federation Hub tab uses.
* One Docker host, mock Ollamas, flat federation (no nested hub). Nested hubs are covered by the Go tests (`TestNestedHubsThreeLevels`).

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `up --wait` fails for `site` | Read `logs site`. A missing key file means `site-setup` did not run or failed; a TLS error means `fed-init` ran without `FED_INIT_SITE_OUT` (an old node image: rebuild without `--no-build`). |
| `site-setup` fails with a permission error writing the key files | The node image has no `/data` owned by UID 10001, so the new `site_keys` volume is root-owned. Rebuild `p2p-ai/node:dev`. |
| `fed-init` fails on `/site` or `/dirtls` | The node image predates this test (no such directory). Rebuild `p2p-ai/node:dev`. |
| `FAIL the directory lists the site's signed advertisement` | Read `GET /v1/admin/decentralized` on the site (`last_status` per directory) and `logs site`: status 0 means no TLS connection (the CA file in `NODE_EXTRA_CA_CERTS`), 400 an advert the directory refused. |
| `FAIL the site's hub view lists both members` | The site cannot reach the hub: check `DGW_HUB_ADMIN_URL`, the CA file and the monitor key in `logs site`. |
| `FAIL the project chat is answered through the hub's pool` | The site's pool path failed: `DGW_HUB_USER_KEY_FILE` or `DGW_HUB_PROJECT_SECRET_FILE` (it must be under `/data`), or no member serves the model at `trusted`. |
| `FAIL no hub admin answer holds a project pseudonym or the project id` | The hub exposed a project pseudonym in an admin answer: a privacy defect, treat it as a bug. |
| Network `172.29.71.0/24` overlaps | Another network on the host uses the subnet. Change the subnet and `DGW_ADMIN_ALLOW` together in `deploy/compose.hub-site.yml`. |
| `WARNING: Docker cleanup failed; private env file retained` | Run the printed `down` command, then delete the env file. |
