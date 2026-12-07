# Remote connectors: sign-in and token store (ADR-058, phase CN1)

Status: **CN1 built** (2026-12-07), Go gateway, off by default. The design, every phase and the maintainer's answers
are in [chat-connectors-design.md](chat-connectors-design.md). CN2 adds connector tools in agent runs, CN3 the GitHub
entry and a live check, and CN4 the chat app's Settings > Connectors.

## 1. Overview

A key holder can sign in to a remote MCP server that the operator listed, such as GitHub, and the gateway keeps the
OAuth tokens for them. This phase adds the allow-list, the OAuth 2.1 sign-in, the sealed token store, refresh,
revoke and four routes. Tools from a connector are not offered yet (CN2).

## 2. How it works

```mermaid
sequenceDiagram
  participant A as App (key holder)
  participant G as Go gateway
  participant M as Remote MCP server
  participant S as Its authorization server
  A->>G: POST /v1/connectors/github/connect
  G->>M: unauthenticated MCP request -> 401 WWW-Authenticate (resource_metadata, scope)
  G->>M: GET protected resource metadata (RFC 9728): resource must be this mcp_url
  G->>S: GET authorization server metadata (RFC 8414 / OIDC): issuer must match, S256 required
  G-->>A: authorize_url (PKCE S256, state, resource, narrowed scope)
  A->>S: person signs in and agrees
  S->>G: GET /v1/connectors/oauth/callback?code&state&iss
  G->>S: token request (code_verifier, resource, client auth)
  G->>G: seal tokens (AES-256-GCM, AAD = key id + connector), save owner-only
```

* Code: `P2P-AI-Gateways/Go/internal/gateway/connectors.go` (catalog, settings, start-up),
  `connector_oauth.go` (discovery, PKCE, state, exchange, refresh, revoke), `connector_store.go` (sealed records),
  `connectors_api.go` (routes).
* Discovery results are kept for an hour per connector. A sign-in waits at most 10 minutes for the callback.
* `accessToken` refreshes a token that expires within 60 seconds, keeps a rotated refresh token, and marks the
  sign-in `expired` when the refresh fails. CN2 uses it for tool calls.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Tokens stolen from storage | Sealed with AES-256-GCM (Go standard library), random 96-bit nonce per write, AAD = version + key id + connector id; key from an owner-only file; store file owner-only and atomic | NIST SC-13, SC-28, SC-12; CWE-311, CWE-312 |
| A record moved to another key | Does not open (AAD binding); tested | CWE-639 |
| Wrong or lost key file | Start-up stops instead of overwriting records it cannot read | CWE-636 |
| Tokens leaking through the API, logs or URLs | No route returns tokens, secrets or endpoints; logs and audit carry key id, connector and status only; tokens never in a query string | CWE-200, CWE-532, CWE-598 |
| Code interception, CSRF on the callback | PKCE S256 always (services without S256 refused); state of 32 random bytes, single use, 10 minutes, bound to key, connector, verifier and issuer | RFC 7636, RFC 9700; CWE-352 |
| Token replay at another service | RFC 8707 `resource` in authorization, token and refresh requests | MCP authorization spec |
| Mix-up of authorization servers | Resource metadata must name this `mcp_url`; server metadata must name the issuer it was fetched for; `iss` in the answer must match and is required when the server says it sends it | RFC 9728, RFC 8414, RFC 9207 |
| SSRF through a connector or metadata address | Only operator-listed https addresses; endpoints from metadata checked the same way; the dialer refuses private, loopback, link-local and other special addresses after DNS; no redirects; 10 s timeout; answers capped at 64 KiB (tokens 8 KiB) | OWASP API7; CWE-918, CWE-400 |
| Over-broad access | Scopes are the overlap of the operator's list and what the server asks for | NIST AC-6 |
| Guessing states, floods | Unknown states count as failures for the client address; pending sign-ins capped at 8 per key and 4096 in all | NIST AC-7; CWE-400 |
| Hostile text on the callback page | A static page with fixed sentences, deny-all CSP, no referrer, no caching; the service's error text is not echoed | CWE-79 |
| Connectors on by accident | `GATEWAY_CONNECTORS=off` by default; `admin` or `all` needed; account tokens cannot use the routes | NIST CM-7, AC-3 |

Writing code to these controls does not make a deployment compliant with any standard; that needs an assessment.

## 4. How to use it

```sh
umask 077
head -c 32 /dev/urandom > /etc/p2p-ai/connector.key
# /etc/p2p-ai/connectors.json: see ../files/connectors.md
export GATEWAY_CONNECTORS=all
export GATEWAY_CONNECTORS_FILE=/etc/p2p-ai/connectors.json
export GATEWAY_CONNECTOR_KEY_FILE=/etc/p2p-ai/connector.key
export GATEWAY_CONNECTOR_STORE_FILE=/var/lib/p2p-ai/connectors.json
export GATEWAY_CONNECTOR_CALLBACK_URL=https://gw.example.org/v1/connectors/oauth/callback
```

Register the callback address as the redirect URI of your OAuth app at the service. Then, as a key holder:

```sh
curl -sS -H "Authorization: Bearer $KEY" "$GW/v1/connectors"
curl -sS -X POST -H "Authorization: Bearer $KEY" "$GW/v1/connectors/github/connect"   # open authorize_url
curl -sS -X DELETE -H "Authorization: Bearer $KEY" "$GW/v1/connectors/github"          # disconnect
```

## 5. Dependencies

None added: Go standard library only (`crypto/aes`, `crypto/cipher`, `crypto/rand`, `crypto/sha256`, `net/http`).
`govulncheck` was not available in this cloud session (2026-12-07). Run it before release:
`cd P2P-AI-Gateways/Go && govulncheck ./...`.

## 6. Limitations and known risks

* Sign-ins live in one gateway process: connectors are refused with `GATEWAY_REDIS_URL` until the store is shared.
* Without `GATEWAY_CONNECTOR_STORE_FILE`, people sign in again after each restart.
* Services must support PKCE S256 and RFC 9728 metadata, the MCP authorization spec of 2025-11-25 or later. Others
  are refused.
* Dynamic client registration is not used. Services without Client ID Metadata Documents need a pre-registered
  `client_id` in the file.
* A `resource_metadata` address longer than 1000 characters in the challenge is ignored, and the well-known
  addresses are tried instead.
* The gateway holds many people's tokens: a gateway compromise exposes them. Mitigations: sealing, a separate key file,
  revoke on disconnect, off by default.
* Tools and the chat app's Connectors page come in CN2 and CN4.

## 7. Troubleshooting

| Message | Fix |
|---|---|
| `this gateway does not offer connectors to this key (GATEWAY_CONNECTORS)` | The operator has connectors off, or set to `admin` |
| `the sign-in could not start: the service did not return protected resource metadata` | The MCP server does not follow the current MCP authorization spec; remove it from the file |
| `... the authorization server does not offer PKCE S256` | Refused by design |
| `... the service needs a registered client id` | Add `client_id` (and `client_secret_file` if the service needs one) to the entry |
| Callback page: "This sign-in has expired or was already used" | Start again; a sign-in lasts 10 minutes and works once |
| Start-up: `a record does not open with GATEWAY_CONNECTOR_KEY_FILE` | Wrong key file; restore the right one, or move the store file away (everyone signs in again) |

## 8. Test evidence

- [`2026-12-07_093040Z_gateway-connectors_60fd358`](../../HistoryTest/runs/2026-12-07_093040Z_gateway-connectors_60fd358/RUN.md) Go gateway module, 8/8 packages ok;
- [`2026-12-07_093650Z_gateway-connectors_60fd358`](../../HistoryTest/runs/2026-12-07_093650Z_gateway-connectors_60fd358/RUN.md) the 6 connector tests and the config schema test, 7/7 pass;
- [`2026-12-07_093653Z_gateway-connectors_60fd358`](../../HistoryTest/runs/2026-12-07_093653Z_gateway-connectors_60fd358/RUN.md) check_api_docs: connector routes documented (exit 1 only for 3 node routes already missing on main).
