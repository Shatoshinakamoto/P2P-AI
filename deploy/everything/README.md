# deploy/everything: the whole system on one machine, with local HTTPS

> **Deprecated (ADR-025 follow-up, 2026-11-17).** This bundle is replaced by [`deploy/volunteer`](../volunteer/) and the P2P-AI desktop app and is removed after the next release. It still works and still gets security fixes until then.

An overlay on the root `docker-compose.yml` that puts the web app and API behind HTTPS with a certificate authority
made for this machine. **Step-by-step guide: [dockers.md section 6](../../dockers.md#6-everything-on-one-machine-with-local-https).**
Full page: [everything-bundle](../../docs/features/everything-bundle.md).

| File | What it does |
|---|---|
| `setup.sh`, `setup.ps1` | Write `deploy/.env`, build the ingress image, make the local CA and server certificate in `.local-tls/` |
| `compose.tls.yml` | Overlay: the ingress serves HTTPS with that certificate |

**Security:** the CA key is owner-only and never mounted into a container; only the server certificate and key are.
