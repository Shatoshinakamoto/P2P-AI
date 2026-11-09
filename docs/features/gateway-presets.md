# Gateway presets and language gateway images

## 1. Overview
The peer gateway product starts with every optional feature off. A **preset** is a small env file in
`deploy/gateway/presets/` that turns one group of features on; you append it to `.env`. The release also
publishes the gateway in every implementation language as its own signed image. Added 2026-11-09.

| Preset | Turns on | Needs |
|---|---|---|
| `minimal` | nothing (resets to the safe baseline) | none |
| `exec` | `GATEWAY_EXEC=admin`: signed code jobs, admin key only | nodes started with a sandbox (`setup.sh --sandbox`) |
| `workspace` | workspace sync and file tools | nodes with workspace support |
| `context-pool` | per-project context search | none |
| `agents` | agent runs and the MCP endpoint | none |
| `all-dev` | exec (admin), workspace, context pool, agents, MCP | all of the above |

## 2. How it works
`cat presets/<name>.env >> .env`, then `docker compose up -d`. Compose reads the last value of a key, so a
later preset wins over an earlier one; `minimal` last resets everything. Every key in a preset is one that
`deploy/gateway/compose.yml` already reads (checked by `scripts/test_release.py`).

Language images: `gateway` (Go) is the product image. `gateway-python`, `gateway-rust` and
`gateway-typescript` implement the same HTTP API ([../language-roadmap.md](../language-roadmap.md)) but have no
node port, so remote peer nodes can only attach to the Go gateway. Use them where you want that implementation
behind your own routing; they are signed and scanned like the others.

### Web app (HTTPS)
The web app is an opt-in Compose profile: `docker compose --profile web up -d`. It adds `web` (the app) and
`web-tls` (an ingress that serves the web app on port 3000 over HTTPS with the gateway's own certificate,
`WEB_BIND`/`WEB_PORT`). The web app calls the gateway over TLS under its public name: set
`GATEWAY_PUBLIC_HOST` to a name in the gateway certificate; Compose gives the gateway that name as a network
alias, so the certificate verifies. For a private CA put `ca.pem` in `tls-ca/` (or `WEB_GATEWAY_CA_DIR`) and set
`WEB_GATEWAY_CA_FILE=/ca/ca.pem`; the web process then trusts that CA (verification stays on). The web app uses
the admin key from `.env` for its server-side calls; set `WEB_ADMIN_EMAIL`, `WEB_ADMIN_PASSWORD` and `WEB_DATA_KEY`
for the first administrator and encrypted storage ([../configuration/gateway-compose.md](../configuration/gateway-compose.md)).

## 3. How it is secure
* Presets contain settings only, no secrets (a test refuses key names with KEY, TOKEN, SECRET, PASSWORD).
* `exec` and `all-dev` use `GATEWAY_EXEC=admin`, the stricter value (NIST AC-6, CM-7). Set `all` yourself only
  with per-key quotas you trust ([sandbox-runner.md](sandbox-runner.md)).
* The web profile adds no published port except 3000 (bound to loopback by default), keeps TLS 1.2+, never mounts the TLS key into the web app, and runs read-only with all capabilities dropped (CIS Docker 5.3, 5.12, 5.25). The `web-tls` proxy runs as the gateway's UID because `tls/gateway.key` is readable only by it.
* Each preset widens the attack surface; `all-dev` the most. Enable only what you use. Node approval stays on.

## 4. How to use it
```
cd deploy/gateway
cat presets/workspace.env presets/context-pool.env >> .env
docker compose up -d
```
Check with `docker compose exec gateway env | grep ^GATEWAY_`.

## 5. Dependencies
None beyond the gateway image.

## 6. Limitations
Presets are additive text; undoing one means appending `minimal.env` or editing `.env`. Federation settings are
not preset yet (the product Compose file does not pass them through).

## 7. Troubleshooting
| Symptom | Fix |
|---|---|
| `/v1/runs` answers 404 | `GATEWAY_EXEC` is `off`: append `presets/exec.env`. |
| Jobs queue forever | No node with a sandbox is approved: start one with `--sandbox`. |
| A setting has no effect | Compose reads the last duplicate key; check the end of `.env`. |
