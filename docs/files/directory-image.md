# Discovery directory image (`deploy/Dockerfile.directory`)

## What it is

`deploy/Dockerfile.directory` builds the container image of the discovery directory (`decentralized/directory`, [features/decentralized-directory.md](../features/decentralized-directory.md)).

- Gateways publish signed advertisements to the directory and read the list back.
- It keeps records in memory only and needs no secrets.
- Added 2026-11-12 for the hub-and-site Compose stack: `deploy/compose.hub-site.yml` runs it with its own TLS leaf, and the site advertises itself in it ([configuration/compose-hub-site.md](../configuration/compose-hub-site.md), [commands/p2p-docker-hub-site.md](../commands/p2p-docker-hub-site.md)).

## Image layout and defaults

- `/app/dist/directory/src` and `/app/dist/protocol/src` hold compiled ES modules only.
- `/app/package.json` holds `{"type":"module"}`.
- There is no writable path, so run the container with a read-only root.

| Variable | Image default | Note |
|---|---|---|
| `DIRECTORY_LISTEN` | `0.0.0.0:8787` | listen inside the container; publish the port only where needed |
| `DIRECTORY_TLS_CERT`, `DIRECTORY_TLS_KEY` | none | Mounted PEM files: serve HTTPS directly. Gateways accept only `https` directory URLs, so set these or put a TLS proxy in front. |
| `DIRECTORY_MAX_RECORDS`, `DIRECTORY_RATE_PER_MIN`, `DIRECTORY_MAX_PER_SOURCE`, `DIRECTORY_TRUST_PROXY`, `DIRECTORY_REACH_RENDEZVOUS` (`_HOST`, `_MAX`) | as in the feature page | limits; `DIRECTORY_TRUST_PROXY=1` only behind a proxy you run |

## Example Compose service (placeholders only)

```yaml
directory:
  image: p2p-ai/directory:dev
  read_only: true                     # CIS Docker 5.12
  cap_drop: [ALL]                     # CIS Docker 5.3
  security_opt: [no-new-privileges:true]
  secrets: [directory_tls_cert, directory_tls_key]
  environment:
    DIRECTORY_TLS_CERT: /run/secrets/directory_tls_cert
    DIRECTORY_TLS_KEY: /run/secrets/directory_tls_key
  healthcheck:
    test: ["CMD", "node", "-e", "require('https').get({host:'127.0.0.1',port:8787,path:'/healthz',rejectUnauthorized:false},r=>process.exit(r.statusCode===200?0:1)).on('error',()=>process.exit(1))"]
```

The TLS key file must be readable by uid 10001.

## How it is secure

- **Pinned base.** The base is pinned by digest, the same as the site image. Base packages are upgraded from the pinned APT snapshot, and the pin check passes (NIST CM-2, SI-2).
- **Build-only dependencies.** Dev dependencies come from the lockfile with `npm ci` and exist only in the build stage.
- **Minimal runtime.** The runtime has no package manager (CIS Docker 4.3), runs as uid 10001 and has nothing to write.
- **TLS floor.** TLS is 1.2 or newer (NIST SP 800-52r2). A proxy CA needed at build time is a BuildKit secret, never a layer.

## Changing it

1. Rescan the image with `trivy image --scanners vuln --severity HIGH,CRITICAL --ignore-unfixed p2p-ai/directory:dev`.
2. Run `scripts/directory-image-smoke.sh` ([commands/directory-image-smoke.md](../commands/directory-image-smoke.md)).

## Test evidence

HistoryTest runs `decentralized-directory-image` (build, smoke, trivy) and `decentralized-directory` (unit tests incl. HTTPS) of 2026-11-12.
