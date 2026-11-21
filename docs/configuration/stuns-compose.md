# `deploy/stuns/compose.yml` and `.env`: one P2P-AI-Stuns server

**Location:** `deploy/stuns/compose.yml`, plus `deploy/stuns/.env`, which you copy from `.env.example` and git
ignores. **Format:** Docker Compose v2 YAML, with variables from `.env`. **Load order:** the shell environment
overrides `.env`, which overrides the defaults in the file. **Reload:** `docker compose -f deploy/stuns/compose.yml up -d`.
Feature: [features/p2p-ai-stuns.md](../features/p2p-ai-stuns.md).

## `.env` keys

| Key | Type | Default | Allowed | Required | Description and security impact |
|---|---|---|---|---|---|
| `STUNS_PUBLIC_HOST` | string | empty | lower-case host name or IPv4, at most 253 characters | to register | The name the registry probes and the apps use. It must be a DNS-only record: Cloudflare's proxy drops UDP |
| `STUNS_PUBLIC_PORT` | int | `3478` | 1-65535 | no | The public UDP port, published on the host |
| `STUNS_REGISTRY_URL` | URL | empty | `https://` with no credentials, query or fragment | no | The master registry. Empty: the server answers STUN only (dormant). Plain http is refused |
| `STUNS_INTERVAL_S` | int | `300` | 60-600 | no | Seconds between sign-ups. Each one is valid for 900 s |
| `STUNS_BIND` | IP | `0.0.0.0` | an address of this host | no | The host address UDP is published on |
| `STUNS_IMAGE` | image | `p2p-ai/stuns:dev` | a reference, best pinned by digest | no | A released image instead of a local build. Pin it by digest (SLSA) |

No key here is secret.

## Fixed settings in `compose.yml`

| Setting | Value | Why |
|---|---|---|
| `STUNS_LISTEN` | `0.0.0.0:3478` | Inside the container; the host port comes from `STUNS_PUBLIC_PORT` |
| `STUNS_KEY_FILE`, `STUNS_CREATE_KEY` | `/key/stuns.seed`, `1` | The server key is created 0600 on first start in the `stuns_key` volume and kept across upgrades (CWE-732, CWE-798). Back up the volume if the key is in the registry's allow-list |
| `ports` | `3478/udp` only | STUN is all this server does (NIST SC-7) |
| `read_only`, `cap_drop: ALL`, `no-new-privileges`, `user: 10008:10008` | | CIS Docker 5.12, 5.3, 5.25, 4.1 |
| `mem_limit: 64m`, `pids_limit: 64` | | Bounded resources (CIS Docker 5.10, 5.28) |
| `logging` | json-file, 10 MB x 3 | Bounded logs. They hold counts and the server's own public name, never client addresses (CWE-532) |

The other `p2preach stuns` variables are `STUNS_CA_FILE` (a private CA for the registry) and `STUNS_ALLOW_HTTP`
(**INSECURE, DEV ONLY**). They are not set here and are documented in [commands/p2preach.md](../commands/p2preach.md).

## Example `.env`

```
STUNS_PUBLIC_HOST=stun1.example.org
STUNS_REGISTRY_URL=https://registry.example.org
# STUNS_PUBLIC_PORT=3478
# STUNS_INTERVAL_S=300
```
