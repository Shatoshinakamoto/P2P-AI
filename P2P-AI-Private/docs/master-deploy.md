# Deploying the master gateway (`deploy/`)

Status: built 2026-11-21 (ADR-032 phase 3). Tested locally (Compose on loopback). The quick tunnel and the real
domain are not tested yet: this cloud's network blocks trycloudflare.com, so that first run happens on Pheonix's
machine.

## 1. Overview

`deploy/compose.yml` runs the master on one server: the **root hub** (the public Go gateway's `federation-hub`,
open joining), the **registry** (`master/registry`), optionally the project's first **P2P-AI-Stuns** server, and
optionally a **Cloudflare Tunnel**, so the server opens no inbound TCP port. `deploy/master-init.sh` makes the keys
and settings once.

## 2. How it works

```mermaid
flowchart LR
  subgraph internet
    M[volunteer gateways] -->|https members.domain| CF[Cloudflare edge]
    U[hub users] -->|https master.domain| CF
    A[apps] -->|https registry.domain| CF
    S2[apps and agents] -->|UDP 3478, DNS-only| ST
  end
  CF -->|tunnel, outbound from the server| CD[cloudflared]
  subgraph server [master server, Compose network "master"]
    CD -->|https, origin CA| HUB[hub :8080 API, :8443 members]
    CD -->|http| REG[registry :8787]
    ST[stuns :3478/udp] -->|signed register every 5 min| REG
    REG -->|one STUN probe| ST
  end
```

| Service | Image (built here) | User | Listens | Published |
|---|---|---|---|---|
| `hub` | `deploy/Dockerfile.hub` from the P2P-AI checkout | 10001 | 8080 API, 8443 members (TLS, origin cert) | none |
| `registry` | `deploy/Dockerfile.registry` from `master/` | 10001 | 8787 | none |
| `stuns` (profile `stuns`) | P2P-AI `deploy/Dockerfile.stuns` (`p2preach stuns`, static binary on `scratch`) from the checkout | 10008 | 3478/udp | `3478/udp` (STUN cannot go through Cloudflare) |
| `cloudflared` (profile `tunnel`) | `cloudflare/cloudflared:2025.11.1` by digest | 65532 | outbound only | none |
| `quick-members`, `quick-registry` (profile `quick-tunnel`) | same | 65532 | outbound only | none |

`compose.local.yml` adds loopback ports (18080, 18443, 18787, 3478/udp on 127.0.0.1) and the dev-only address
override, for local test runs.

## 3. How it is secure

* **No inbound TCP**: only the tunnel reaches the hub and the registry (CIS Docker 5.13, NIST SC-7). The only
  published port is STUN's UDP port, which answers Binding requests and nothing else.
* **Hardening on every service**: non-root numeric users, read-only root, `cap_drop: ALL`, `no-new-privileges`,
  small tmpfs, memory and process limits, rotated logs (CIS Docker 5.3, 5.10, 5.12, 5.25, 5.28). Checked on the
  running containers in the test record.
* **Secrets are files** in `deploy/secrets/` (git-ignored), 0600 and owned by the service user that reads them;
  nothing secret is in `compose.yml` or `.env` (CWE-798, CWE-526). The origin CA key is deleted after it signs the
  hub's certificate.
* **The root key is never on the server** (NIST SP 800-57). The server makes only the online key; the offline
  machine signs its certificate. `--local-test` makes a key named `TEST-root.seed` for local runs only.
* **Origin TLS**: cloudflared checks the hub's certificate against the private origin CA for the name `hub`; TLS
  verification is never turned off (NIST SC-8).
* **The master never joins itself**: `GATEWAY_MASTER=off` on the hub, whatever address a release builds in.
* **Least function**: the hub has no Ollama and no code execution (`GATEWAY_P2P_ONLY`, `GATEWAY_EXEC=off`).
* **Pinned images**: cloudflared by digest; our images from digest-pinned bases (SLSA). Update a tag only together
  with its digest and a CVE check.

## 4. How to use it

### Local test run (no domain)

```bash
deploy/master-init.sh --p2p-ai ../P2P-AI --local-test       # add --build-ca FILE behind a TLS-inspecting proxy
docker compose -f deploy/compose.yml -f deploy/compose.local.yml --profile stuns up -d --build
python3 master/local/master_local.py --compose --p2p-ai ../P2P-AI
docker compose -f deploy/compose.yml -f deploy/compose.local.yml --profile stuns down -v   # before the next run
```

### Quick tunnel (a real internet test without a domain)

```bash
docker compose -f deploy/compose.yml --profile stuns --profile quick-tunnel up -d --build
docker compose -f deploy/compose.yml logs quick-members quick-registry | grep trycloudflare.com
```

Point a volunteer gateway on another machine at it: `GATEWAY_MASTER_URL=https://<random>.trycloudflare.com`
(the members URL) and `GATEWAY_MASTER_HUB_KEYS=<docker compose exec hub cat /data/hub-command.pub>`. The quick URLs
change on every start and have no uptime promise: test only.

### The real domain

1. On the master server: `deploy/master-init.sh --p2p-ai ../P2P-AI --tunnel-token-file token.txt`. It prints the
   online public key.
2. On the **offline** machine: `npm run keytool -- cert root.seed <online public key> 90 online.cert.json`; bring
   `online.cert.json` back and run `deploy/master-init.sh --online-cert online.cert.json`.
3. In the Cloudflare dashboard, tunnel public hostnames:
   * `master.<domain>` to `https://hub:8080` and `members.<domain>` to `https://hub:8443`, both with the origin TLS
     settings Origin Server Name `hub` and CA Pool `/run/secrets/origin_ca` (that file is mounted into the
     cloudflared container). Never turn on "No TLS Verify". This part is untested until the live run;
   * `registry.<domain>` to `http://registry:8787`.
   * `stun1.<domain>`: an **A record, DNS-only (grey cloud)**, to the server's public IP; set
     `MASTER_STUNS_PUBLIC_HOST=stun1.<domain>` and `MASTER_STUNS_REGISTRY_URL=https://registry.<domain>`,
     `MASTER_STUNS_ALLOW_HTTP=0` in `deploy/.env`.
4. Set `MASTER_TRUST_PROXY_REGISTRY=1`. The registry then rate-limits by the `CF-Connecting-IP` address, believed only
   from the tunnel containers' fixed addresses (`MASTER_TUNNEL_IP`, `MASTER_QUICK_REGISTRY_IP`; `client_ip.ts`).
5. `docker compose -f deploy/compose.yml --profile tunnel --profile stuns up -d --build`.
6. Release step (later, with the release pause lifted): the hub's command key (`/data/hub-command.pub`), the members
   URL and the root public key go into the public `DefaultMasterURL` / `DefaultMasterHubKeys` (M7).

### `deploy/.env` keys

| Key | Default | Allowed | Description and security |
|---|---|---|---|
| `P2P_AI_DIR` | none (required) | path | P2P-AI checkout the hub and Stuns images build from; pin its commit in your notes |
| `MASTER_HUB_ID` | `p2p-ai-master` | text | The hub id members pin with its key |
| `MASTER_OPEN_MAX` | `200` | 1-1000 | Most open-joined members at once (CWE-770) |
| `MASTER_STUNS_KEYS` | set by init | base64 keys | Project Stuns servers allowed to register |
| `MASTER_STUNS_OPEN` | `false` | `true`/`false` | Volunteer Stuns servers (M6) |
| `MASTER_ALLOW_PRIVATE` | `0` | `0`/`1` | **INSECURE, DEV ONLY** (compose.local.yml sets it) |
| `MASTER_TRUST_PROXY_REGISTRY` | `0` | `0`/`1` | `1` behind the tunnel. Forwarded addresses are believed only from the tunnel addresses below (2026-12-03 fix P7-S1: before, any peer's leftmost X-Forwarded-For entry was believed, which a client controls) |
| `MASTER_STUNS_PUBLIC_HOST` | none (required for `stuns`) | name or IPv4 | The DNS-only name apps use |
| `MASTER_STUNS_PUBLIC_PORT` | `3478` | 1-65535 | Public UDP port |
| `MASTER_STUNS_BIND` | `0.0.0.0` | IP | Host address the UDP port binds |
| `MASTER_STUNS_REGISTRY_URL` | `http://registry:8787` | URL | https for a registry elsewhere |
| `MASTER_STUNS_ALLOW_HTTP` | `1` | `0`/`1` | http only on the private Compose network; `0` with an https URL |
| `MASTER_SUBNET` | `172.31.250.0/24` | IPv4 CIDR | The Compose network; change it only if it clashes with a host network |
| `MASTER_TUNNEL_IP`, `MASTER_QUICK_TUNNEL_IP`, `MASTER_QUICK_REGISTRY_IP` | `172.31.250.10`, `.11`, `.12` | addresses in `MASTER_SUBNET` | Fixed addresses of the tunnel containers; the hub (`.10`, `.11`) and the registry (`.10`, `.12`) believe forwarded client addresses only from these |
| `MASTER_TEST_ROOT_PUBLIC_KEY` | `--local-test` only | base64 | Pinned by the local test; never in releases |

### `deploy/secrets/` files

| File | Secret | Owner | Made by |
|---|---|---|---|
| `hub_admin_key`, `hub_signing_key` | yes | 10001 | init (openssl rand) |
| `origin.key` / `origin.crt` / `origin-ca.pem` | key yes / no / no | 10001 / - / - | init (private P-256 CA, 1 year) |
| `online.seed` | yes | 10001 | init (keytool) |
| `online.cert.json` | no | - | offline root (`--online-cert`), or init `--local-test` |
| `stuns.seed` | yes | 10008 | init |
| `tunnel_token` | yes | 65532 | init `--tunnel-token-file` (empty otherwise) |
| `build_ca.pem` | no | - | init `--build-ca` (empty otherwise) |
| `TEST-root.seed` | yes, TEST only | root of the host | init `--local-test` |

### `master-init.sh` options

| Option | Argument | Description |
|---|---|---|
| `--p2p-ai` | folder | P2P-AI checkout (required on the first step) |
| `--local-test` | none | Also a TEST root key and its certificate; `MASTER_STUNS_PUBLIC_HOST=stuns` |
| `--tunnel-token-file` | file | Cloudflare Tunnel token, copied 0600 |
| `--build-ca` | file | Proxy CA used only while images build |
| `--online-cert` | file | Second step on a real server: install the certificate from the offline root |
| `-h`, `--help` | none | Usage |

It needs openssl, node and docker; exit 0 on success, 2 on any error, and it never overwrites `deploy/secrets/`.
It uses one throwaway root container (pinned Alpine, no network) to hand key files to the service users.

## 5. Dependencies

| Name | Version | Purpose | Check |
|---|---|---|---|
| cloudflare/cloudflared | 2025.11.1, `sha256:89ee50ef...` | tunnel | pinned 2026-11-21; run `trivy image` before the live run (not run in this cloud) |
| golang (build) | 1.27.4-alpine, digest as P2P-AI | hub, stuns (`p2preach`) | same pins as the public images |
| alpine | 3.24, digest as P2P-AI | hub base | same |
| node | 22-trixie-slim, digest as P2P-AI | registry | same; `npm audit` 0 vulnerabilities |

## 6. Limitations and known risks

* **Hub client addresses behind the tunnel**: the hub believes `CF-Connecting-IP` only from the two tunnel
  containers' fixed addresses (`GATEWAY_TRUSTED_PROXIES`, public P2P-AI gateway, 2026-11-21), so its per-IP limits
  count real clients. This needs the P2P-AI checkout at that change or later; an older hub ignores the setting and
  sees one address for everyone.
* One master server: if it is down, gateways keep their own work; new joins and lists wait.
* Members accumulate in `hub_data`; the local test expects a fresh stack (`down -v`).
* The STUN server sees the public address of everyone who asks it (that is what STUN is), as the setup hint says.

## 7. Troubleshooting

* `deploy/secrets already exists`: init never overwrites keys; move the folder away to start over.
* Build fails with `x509: certificate signed by unknown authority`: you are behind a TLS-inspecting proxy; pass
  `--build-ca` with its CA.
* Build fails with `429 Too Many Requests` from Docker Hub: wait, log in, or configure a registry mirror.
* The `stuns` log shows `refused, status 422 probe_failed`: the registry could not reach UDP 3478 on `MASTER_STUNS_PUBLIC_HOST`
  (firewall, or an orange-cloud record).
* The `stuns` log shows `refused, status 403 not_allowed`: its public key (logged at start) is not in
  `MASTER_STUNS_KEYS`. The full list of `p2preach stuns` messages is in P2P-AI `docs/features/p2p-ai-stuns.md`.
* A member log says `x509` for the master: the members hostname's origin settings (server name `hub`, origin CA).

## 8. Test evidence

* Compose on loopback, 2026-11-21: [HistoryTest/runs/2026-11-21_155126Z_master-compose_cdd7b5c](../HistoryTest/runs/2026-11-21_155126Z_master-compose_cdd7b5c/RUN.md): 59 passed, 0 failed (registry tests, container hardening, published ports, local run against the containers 17/17, native 18/18). The tunnel profiles are not tested yet.
* Forwarded client addresses, 2026-11-21: [HistoryTest/runs/2026-11-21_161401Z_master-proxy_10f4cad](../HistoryTest/runs/2026-11-21_161401Z_master-proxy_10f4cad/RUN.md): from the tunnel address the hub logs the CF-Connecting-IP client; a spoofed header from another address is ignored; local run 17/17.
* The Stuns service from the public P2P-AI-Stuns image, 2026-11-21: [HistoryTest/runs/2026-11-21_182317Z_master-stuns_cfb30ed](../HistoryTest/runs/2026-11-21_182317Z_master-stuns_cfb30ed/RUN.md): Compose 17/17, container hardening inspected.
