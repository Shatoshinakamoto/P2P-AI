# Federation Hub site image (`deploy/Dockerfile.site`)

## What it is

`deploy/Dockerfile.site` builds the container image of the Federation Hub site. The image holds the decentralized gateway (`decentralized/gateway`) and serves the decentralized web app (`decentralized/web`) on one port.

- The hub-and-site Compose stack (slice 7j, `deploy/compose.hub-site.yml`, [configuration/compose-hub-site.md](../configuration/compose-hub-site.md)) runs it; `scripts/p2p.py docker-hub-site` tests it ([commands/p2p-docker-hub-site.md](../commands/p2p-docker-hub-site.md)).
- It reads the settings of [features/decentralized-gateway.md](../features/decentralized-gateway.md).
- Added 2026-11-12, at the request of the roadmap thread for slice 7j.

## Image layout

| Path | Contents |
|---|---|
| `/app/decentralized/gateway` | compiled gateway (`dist/`), `package.json`, and two relative links in `node_modules/` to the protocol library and the base TypeScript gateway |
| `/app/decentralized/protocol`, `/app/P2P-AI-Gateways/TypeScript` | compiled JavaScript and `package.json` (its `exports` map) only |
| `/app/decentralized/web/dist` | the built web app (static files) |
| `/data` | state: projects, accounts, peers, gateway state (mount a volume; owned by uid 10001, mode 700) |

## Defaults set in the image

These defaults point only at paths in the image or under `/data`. Every key and every URL comes from the operator.

| Variable | Default | Why |
|---|---|---|
| `GATEWAY_LISTEN` | `0.0.0.0:8080` | listen inside the container; publish the port only where needed |
| `DGW_WEB_DIR` | `/app/decentralized/web/dist` | serve the web app |
| `DGW_PROJECTS_DIR` | `/data/projects` | projects on the volume |
| `DGW_PEER_STATE_FILE` | `/data/peers.json` | discovery state on the volume |
| `GATEWAY_STATE_FILE` | `/data/state.json` | gateway state on the volume |

## Settings a Compose service sets

| Variable | Required | Value |
|---|---|---|
| `GATEWAY_ADMIN_KEY_FILE` | yes | mounted secret (owner-only); never an inline key |
| `GATEWAY_TLS_CERT`, `GATEWAY_TLS_KEY` | yes off loopback | The gateway refuses plain HTTP on a non-loopback address. `GATEWAY_ALLOW_INSECURE_HTTP=true` is **INSECURE - DEV ONLY**. |
| `DGW_ADMIN_ALLOW` | for the web admin from outside the container | the CIDRs allowed to reach operator routes, for example the Compose network. Keep it narrow. |
| `DGW_ACCOUNTS`, `DGW_ACCOUNTS_FILE`, `DGW_ACCOUNTS_SIGNUP` | optional | email accounts, with the file under `/data`; sign-up `closed` by default |
| `DGW_HUB_ADMIN_URL`, `DGW_HUB_MONITOR_KEY_FILE`, `DGW_HUB_CA_FILE` | for the network map | the hub's API URL, a hub monitor key, and the hub's CA |
| `DGW_HUB_ADMIN_KEY_FILE` | optional | cluster changes from the web admin |
| `DGW_HUB_POOL`, `DGW_HUB_USER_KEY_FILE`, `DGW_HUB_PROJECT_SECRET_FILE` | optional | Pool requests. Put the secret file under `/data`, where it is created on first start. |
| `DGW_FEDERATION_*` | optional | when the site is also a member of the hub |

The full list with defaults is in [features/decentralized-gateway.md](../features/decentralized-gateway.md).

## Example Compose service (placeholders only)

```yaml
site:
  image: p2p-ai/site:dev
  read_only: true                     # root filesystem read-only (CIS Docker 5.12)
  cap_drop: [ALL]                     # no Linux capabilities (CIS Docker 5.3)
  security_opt: [no-new-privileges:true]
  volumes: [site-data:/data]
  secrets: [site_admin_key, site_tls_cert, site_tls_key, hub_monitor_key, hub_ca]
  environment:
    GATEWAY_ADMIN_KEY_FILE: /run/secrets/site_admin_key
    GATEWAY_TLS_CERT: /run/secrets/site_tls_cert
    GATEWAY_TLS_KEY: /run/secrets/site_tls_key
    DGW_ADMIN_ALLOW: 172.30.0.0/24    # the Compose network only
    DGW_ACCOUNTS: "on"
    DGW_ACCOUNTS_FILE: /data/accounts.json
    DGW_HUB_ADMIN_URL: https://hub:8080
    DGW_HUB_MONITOR_KEY_FILE: /run/secrets/hub_monitor_key
    DGW_HUB_CA_FILE: /run/secrets/hub_ca
  healthcheck:                         # node only, no extra package in the image
    test: ["CMD", "node", "-e", "require('https').get({host:'127.0.0.1',port:8080,path:'/',rejectUnauthorized:false},r=>process.exit(r.statusCode===200?0:1)).on('error',()=>process.exit(1))"]
```

Secret files mounted into the container must be readable by uid 10001. The gateway refuses key files that group or others can read.

## How it is secure

- **Pinned base image.** The base is pinned by digest. It is the same `node:22-trixie-slim` as `Dockerfile.gateway.typescript`, and `scripts/check-dockerfile-pins.py` passes.
- **Pinned OS packages.** The base image's OS packages are upgraded from the pinned APT snapshot. No package is added (NIST SI-2, CM-2).
- **Locked dependencies.** Dependencies come from the committed lockfiles through `npm ci` (CWE-494).
- **No package manager at runtime.** The image has no npm, npx, corepack or yarn (CIS Docker 4.3, NIST CM-7).
- **Non-root user.** The container runs as uid 10001 and writes only to `/data`.
- **Runs hardened.** It works with a read-only root, all capabilities dropped and no-new-privileges. The smoke test runs it that way.
- **No secrets in the image.** A proxy CA needed at build time is passed as a BuildKit secret, so it never lands in a layer.

## Changing it

Review a Dockerfile change like a code change, and rescan the image afterwards:

```
trivy image --scanners vuln --severity HIGH,CRITICAL --ignore-unfixed p2p-ai/site:dev
```

Then run `scripts/site-image-smoke.sh`. A fixable HIGH or CRITICAL finding blocks a release ([image-vulnerability-review.md](image-vulnerability-review.md)).

## Test evidence

The HistoryTest runs `decentralized-site-image` (build, smoke test, trivy scan) of 2026-11-12.
