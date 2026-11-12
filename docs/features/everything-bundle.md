# The "everything" bundle: gateway, node, Ollama and web on one machine, over HTTPS

## 1. Overview
For someone who wants the whole system on a single computer: one archive (`p2p-ai-everything-<version>.tar.gz`)
holds the root `docker-compose.yml` stack (gateway, Go node, Ollama, web app, ingress), a setup script that makes
the secrets and a **local certificate** for HTTPS, and the signed image references. Added 2026-11-09 at the
maintainer's request. For real deployments with remote peers use the separate peer-node and peer-gateway products
([release-products.md](release-products.md)).

## 2. How it works
```mermaid
flowchart LR
  S[setup.sh / setup.ps1] --> E[deploy/.env secrets<br/>generate_env.py]
  S --> G[ingress gencert<br/>local CA + server cert]
  G --> T[.local-tls/ca/ca.pem<br/>.local-tls/server/]
  B[browser / API client] -- HTTPS 3000, 8080 --> I[ingress]
  T --> I
  I -- http, internal network --> W[web] & GW[gateway]
  N[node + Ollama] -- internal network --> GW
```
`ingress gencert` (deploy/ingress/gencert.go) creates an ECDSA P-256 CA and one server certificate for the names you
give (default `localhost,127.0.0.1`). `deploy/everything/compose.tls.yml` mounts only the server folder into the
ingress, which then serves both ports over TLS (`INGRESS_TLS_CERT`, `INGRESS_TLS_KEY`).

## 3. How it is secure
* TLS 1.2 minimum on both ingress listeners (NIST SP 800-52r2, SC-8; CWE-319). The hops behind the ingress stay on
  internal Docker networks over HTTP, as in the root stack; nothing but the ingress publishes a port.
* The CA private key stays in `.local-tls/ca/` (folder 0700, key 0600) and is never mounted into a container
  (NIST SC-12, CWE-522). The server key is world-readable inside the 0700 folder so the ingress (UID 10002) can read it.
* The CA may sign servers only (MaxPathLen 0); the server certificate is server-auth only and valid at most 365 days.
* The server certificate names its issuer's key (Authority Key Identifier, RFC 5280 4.2.1.1), so strict verifiers
  such as Python 3.13+ and `openssl verify -x509_strict` accept it with verification on (CWE-295). Certificates made
  before 2026-11-12 lack it; delete the TLS folder and run setup again to replace them.
* gencert runs with no network, no capabilities and a read-only root, refuses to overwrite files (O_EXCL) and
  validates names (CWE-20, CWE-59, CWE-732).
* The script never changes the system trust store; trusting the CA is a step the user performs and can undo.
* Risk: anyone who gets `ca.key` can issue certificates your browser trusts once you import `ca.pem`. Keep it
  private or delete it. Do not share the CA between machines.

## 4. How to use it
```
tar xzf p2p-ai-everything-v1.0.0.tar.gz && cd p2p-ai-everything-v1.0.0
sh deploy/everything/setup.sh                      # Windows: .\deploy\everything\setup.ps1
docker compose --env-file deploy/.env -f docker-compose.yml -f deploy/everything/compose.tls.yml \
  --profile p2p-node up -d --no-build              # setup.sh already copied the P2P_*_IMAGE lines of RELEASE-IMAGES.env into deploy/.env
```
Open https://localhost:3000. Add other host names for LAN access: `setup.sh --names localhost,127.0.0.1,pc.lan`
(the API and web ports are bound to loopback by the root file; publishing them on the LAN is your decision).
Verify the archive first: [release-process.md](release-process.md).

## 5. Dependencies
Docker with Compose v2, Python 3 (secrets script). Images: gateway, node-go, web, ingress from the release; Ollama
pinned by digest in the Compose file. The certificate code uses Go's standard library only.

## 6. Limitations
Single host; no TLS between gateway and node (internal network). The certificate must be renewed yearly. Windows
`certutil` import and macOS Keychain steps are manual. Browser trust is per user. Docker-tested on Windows (Docker Desktop): see the PR.

## 7. Troubleshooting
| Symptom | Fix |
|---|---|
| `.local-tls exists` | Remove the folder deliberately and run setup again. |
| Browser warns "not private" | Import `.local-tls/ca/ca.pem` as a trusted root (see the script's output). |
| Ingress restarts, log says `set both INGRESS_TLS_CERT and INGRESS_TLS_KEY` | The overlay file was not passed, or `.local-tls/server` is empty. |
| Windows `curl.exe` says `schannel: the revocation status is unknown` | Add `--ssl-no-revoke`: a local CA has no revocation list. Browsers soft-fail this check and are not affected. |
| Python 3.13+ says `certificate verify failed: Missing Authority Key Identifier` | The certificate was made by gencert before 2026-11-12. Delete the TLS folder and run setup again. Never turn verification off instead. |
| `permission denied` reading the key (Linux) | `chmod 755 .local-tls/server && chmod 644 .local-tls/server/tls.key` (setup does this). |
