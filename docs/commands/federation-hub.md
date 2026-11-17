# `federation-hub`

Runs a P2P-AI federation hub ([features/federation-hub.md](../features/federation-hub.md)): the Go gateway with its
member listener on, so member gateways can join and serve the hub's users. Source:
`P2P-AI-Gateways/Go/cmd/federation-hub/main.go`. Build: `go build ./cmd/federation-hub` in `P2P-AI-Gateways/Go`.

## Synopsis

```
federation-hub
```

**Privileges:** none beyond the gateway's: run it as a non-root user (ports above 1024, for example 8080 for the API
and 8443 for members). It reads its key, members file and TLS files from paths that user owns.

## Flags

None. All configuration comes from environment variables. The command takes no arguments.

## Environment variables

Every `GATEWAY_*` variable of the gateway applies ([P2P-AI-Gateways/SPEC.md](../../P2P-AI-Gateways/SPEC.md)). The ones
that matter for a hub:

| Variable | Default here | Meaning and security impact |
|---|---|---|
| `GATEWAY_FEDERATION_HUB` | `on` when unset | `off` makes the command refuse to start (use the `gateway` command instead) |
| `GATEWAY_FEDERATION_HUB_LISTEN` | none (required) | `host:port` of the member listener; must differ from `GATEWAY_LISTEN` and `GATEWAY_NODE_LISTEN` |
| `GATEWAY_FEDERATION_HUB_KEY_FILE` | none (required) | Secret: the command signing seed, created owner-only on first start. Back it up; members pin its public key |
| `GATEWAY_FEDERATION_HUB_PUBKEY_FILE` | empty | Optional: receives the public key (public information) |
| `GATEWAY_FEDERATION_HUB_MEMBERS_FILE` | none (required) | Secret: token digests, approvals and the pseudonym key ([files/federation-hub-members.md](../files/federation-hub-members.md)) |
| `GATEWAY_FEDERATION_HUB_EXPERIENCE` | `false` | `true` relays experience records between members that opted in ([features/federation-hub.md](../features/federation-hub.md) section 2.5). The hub checks every record, sets its origin from the member file and keeps none. Off: the route answers 403. Refused at start-up when the hub is off |
| `GATEWAY_TLS_CERT`, `GATEWAY_TLS_KEY` | none (required) | Certificate for the API and the member listener. The member listener has no plaintext mode. Renewed files are picked up without a restart (checked at most every 10 s) |
| `GATEWAY_ID` | `gw-1` | The hub id members pin. Choose it once; changing it stops every member until its restart |
| `GATEWAY_EXEC` | `off` | Must stay `off`: the command refuses `admin` or `all` (no code or tool execution on a hub in this version) |
| `GATEWAY_FEDERATION` | `off` | `on` makes this hub also a member of a parent hub (nested hubs, [features/federation-hub.md](../features/federation-hub.md) section 2.8). Its key and token files must differ from the hub's files; it never joins its own hub |
| `GATEWAY_REDIS_URL` | empty | Must stay empty: the hub runs as one replica |
| `GATEWAY_REACH_RENDEZVOUS` | `off` | `on` (ADR-026 phase 3b) serves the HTTPS reach rendezvous on `/v1/reach/*` on the API and member listeners, so members and gateways behind NAT can use the hub for hole-punch signaling as a fallback beside their relays ([features/reach-rendezvous.md](../features/reach-rendezvous.md)). `GATEWAY_REACH_RENDEZVOUS_HOST` and `_MAX` as in the SPEC. Unauthenticated by design: registrations are signed by gateway keys and answers checked by dialers |

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Stopped by SIGINT or SIGTERM |
| 1 | Start-up error (key or members file unsafe or invalid, port in use, TLS files unreadable) |
| 2 | Configuration error (a setting above refused, or any gateway validation error) |

## Output

Log lines on stderr in the gateway's format (`GATEWAY_LOG_FORMAT=text` or `json`). At start it logs the hub id and
the hub public key, never a secret. Every member event and federated request is a structured `federation_hub`
record.

## Examples

Basic (development certificate, everything under `./hub`):

```bash
export GATEWAY_ADMIN_KEY="$(cat /run/secrets/admin_key)" GATEWAY_SIGNING_KEY="$(cat /run/secrets/signing_key)"
export GATEWAY_ID=hub-1 GATEWAY_LISTEN=0.0.0.0:8080 GATEWAY_FEDERATION_HUB_LISTEN=0.0.0.0:8443
export TLS_CERT=./hub/tls.crt TLS_KEY=./hub/tls.key
export GATEWAY_FEDERATION_HUB_KEY_FILE=./hub/hub.key GATEWAY_FEDERATION_HUB_MEMBERS_FILE=./hub/members.json
./federation-hub
```

Common: also publish the public key for member operators and serve the hub's own trusted nodes:

```bash
export GATEWAY_FEDERATION_HUB_PUBKEY_FILE=./hub/hub.pub GATEWAY_NODE_LISTEN=0.0.0.0:8090 \
  GATEWAY_ENROLL_TOKEN="$(cat /run/secrets/enroll)" GATEWAY_NODE_KEY_FILE=./hub/node.key
./federation-hub
```

Advanced: JSON logs to a collector and a model catalog, so members are used only for pinned digests:

```bash
export GATEWAY_LOG_FORMAT=json GATEWAY_MODEL_CATALOG_FILE=/etc/p2p-ai/models.json
./federation-hub 2> >(your-log-shipper)
```

## Security notes

* Keep `GATEWAY_FEDERATION_HUB_KEY_FILE` and the members file owner-only and backed up together; a lost key means
  every member must change `GATEWAY_FEDERATION_HUB_KEYS`, a lost members file means every member must be enrolled
  again.
* The command intentionally has no flag that weakens TLS or opens a plaintext member port.
