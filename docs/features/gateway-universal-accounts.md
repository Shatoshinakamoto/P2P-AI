# Universal account sign-in at the Go gateway (ADR-030 phase A2a)

* **Status:** built 2026-11-17. Phase A2a of [universal-accounts-design.md](universal-accounts-design.md). Phase A1,
  the account service, is [account-service.md](account-service.md).
* **Code:** `P2P-AI-Gateways/Go/internal/gateway/accounts_accept.go`, the `auth()` hook in `server.go`,
  `KeyStore.EnsureFromSecret` in `core.go`, and the settings in `config.go` and `admin_ui.go`.
* **Settings:** `GATEWAY_ACCOUNTS_ACCEPT`, `GATEWAY_ACCOUNTS_HOMES`, `GATEWAY_ACCOUNTS_KEY` (or `_FILE`), documented in
  [configuration/gateway-compose.md](../configuration/gateway-compose.md). They are in the gateway's settings schema, so
  the desktop app's **Gateway settings** page lists them with their help text. The secret is set as a file, like the
  other secrets.
* **Next, A2b:** the federation hub announces its home's key to members, so `GATEWAY_ACCOUNTS_HOMES` becomes optional
  inside a hub; revocations arrive through the hub heartbeat; the home only issues tokens for gateways the hub lists.

## 1. Overview

A person who has a universal account can now use any Go gateway that turned this on, with no per-gateway key. The app
asks the account service (the "home") for a 5-minute token for that gateway and sends it like an API key. The gateway
turns the account into its own ordinary **user key**. Rate limits, the monthly cap, usage, model scopes, trust levels
and project ownership therefore work exactly as for a key the operator issued. The operator also sees the key in the
Keys list (named `acct u_…`) and can cap or delete it.

## 2. How it works

```mermaid
sequenceDiagram
  participant App
  participant Home as Account service
  participant GW as Go gateway (GATEWAY_ID = gw-x)
  App->>Home: POST /token refresh_token, resource=gw-x
  Home-->>App: access token (aud gw-x, sub = pairwise id, 5 min)
  App->>GW: request, Authorization: Bearer <token>
  GW->>GW: not a gateway key? looks like a token? verify with the pinned home key
  GW->>GW: scope for this route? (chat / projects:read / projects:write / missions)
  GW->>GW: key secret = HMAC(GATEWAY_ACCOUNTS_KEY, home, sub) -> find or create the user key
  GW-->>App: the normal answer, counted on that key
```

| Route group | Scope needed |
|---|---|
| `POST /v1/chat/completions`, `/v1/completions`, `/v1/embeddings`, `/api/chat`, `/api/generate`, `/api/embed`, `/api/embeddings`, `/api/show`; `GET /v1/models`, `/v1/models/{id}`, `/api/tags`, `/api/ps`, `/api/version`, `/v1/usage`, `/v1/toolkits`, `/v1/toolkits/stats`, `/v1/peers/capabilities`, `/v1/jobs/{id}` | `chat` |
| `GET`/`HEAD` on `/v1/projects…`, `/v1/sessions/…`, `/v1/files…`, `/v1/uploads…`, `/v1/artifacts…`, `/v1/jobs/{id}/files`, `/v1/exports`, `/v1/workspaces…` | `projects:read` |
| any other method on those | `projects:write` |
| `/v1/agents/runs…`, `/v1/agents/bundles`, `/v1/runs` | `missions` |
| everything else (admin, nodes, federation, reach, `/v1/status`, `/api/pull`, any new route) | refused: needs an API key |

Gateway keys are tried first; only a credential that is not a known key and has the token shape goes to the account
check. With `GATEWAY_ACCOUNTS_ACCEPT=off` (the default) nothing changes at all.

## 3. How it is secure

| Threat (STRIDE) | Control | Reference |
|---|---|---|
| Forged token (Spoofing) | Ed25519 signature checked first against the operator-pinned key of each home; fixed header (no `alg:none`, no algorithm switch); closed claim set | CWE-347, NIST SC-13 |
| Token for another gateway replayed here | Audience must equal this `GATEWAY_ID`; start-up refuses `on` with the default id that many gateways share | CWE-294, RFC 9068 |
| Stolen token | 5-minute lifetime; issued-at not in the future; no lifetime over 10 minutes | CWE-613 |
| Account reaches admin or node routes (Elevation) | Route allow-list per scope; unlisted routes refuse account tokens, so a new route stays closed by default; account keys are always role `user` | NIST AC-3, AC-6, CWE-862, CWE-269 |
| Tracking one person across gateways | The home gives each gateway a different subject (pairwise); this gateway only sees its own | CWE-359 |
| Key secret leaks | Derived with HMAC-SHA-256 from a 32+ character secret that must differ from the admin key and enrollment token; it never leaves the gateway, and only its SHA-256 is stored | NIST SP 800-57, CWE-321, CWE-256 |
| Token guessing | Failed tokens count toward the per-IP lockout like failed keys | CWE-307, NIST AC-7 |
| Shared state down (replicas) | No key can be found or made: answer 503, never let the request through | CWE-636 |
| Plain-text tokens on the wire | Homes must be `https`, except a loopback home for development | CWE-319 |

These are implemented controls, not a compliance assessment.

## 4. How to use it

1. Run an account service ([commands/p2p-accounts.md](../commands/p2p-accounts.md)) and read its public key:
   `curl -s https://accounts.example.org/v1/keys`. Take the `x` value.
2. On the gateway, set a unique id and the three settings (the secret as a file):

   ```dotenv
   GATEWAY_ID=gw-berlin-01
   GATEWAY_ACCOUNTS_ACCEPT=on
   GATEWAY_ACCOUNTS_HOMES=https://accounts.example.org|<x value from /v1/keys>
   GATEWAY_ACCOUNTS_KEY_FILE=/run/secrets/gateway_accounts_key   # 32+ random characters, chmod 600
   ```

3. Restart the gateway. An app that signed in at the home asks for a token with `resource=gw-berlin-01` and uses it
   as the Bearer credential. `scripts/gateway_accounts_e2e.py` does all of this on one machine.

## 5. Dependencies

No new module. The gateway imports the project's own `internal/accounts` package (Go standard library only). The Go
gateway module now pins `toolchain go1.27.4` in `go.mod`: Go 1.26.0 to 1.26.10 have standard library
vulnerabilities that reach the gateway (see the [security log](../SECURITY-LOG.md)). `govulncheck` with Go 1.27.4:
no vulnerabilities (2026-11-17).

## 6. Limitations and known risks

* **Homes are pinned by hand** until A2b. A pinned home can sign in anyone it likes, so pin only services you trust.
* **No live revocation yet.** A disabled account, or one whose session was ended, keeps working at gateways until its
  last token expires (at most 5 minutes). A2b adds hub-pushed revocations. An operator can also delete the `acct u_…`
  key at once; the next token makes a fresh key.
* **Changing `GATEWAY_ACCOUNTS_KEY`** gives every account a new key. Usage and projects stay with the old keys, which
  the operator can delete.
* **One signing key per home** in this phase; when a home rotates its key, update `GATEWAY_ACCOUNTS_HOMES`.
* Only the Go gateway accepts account tokens; it is the one supported gateway.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| Start-up: `needs a unique GATEWAY_ID (not the default)` | Set `GATEWAY_ID` to a name only this gateway uses, and ask for tokens with that `resource` |
| Start-up: `the key for ... must be 32 bytes, base64url` | Copy the `x` value from the home's `/v1/keys` exactly |
| 401 `invalid or missing API key` with a token | The token expired, is for another `GATEWAY_ID`, or comes from a home that is not listed; get a new token for the right `resource` |
| 403 `the sign-in was not granted chat` | The app asked for fewer scopes; sign in again with the needed scope |
| 403 `this route needs an API key` | Account sign-ins cannot use admin, node or federation routes by design |
| 503 `account keys unavailable` | Redis (shared mode) is unreachable; fix it, the gateway fails closed |

## 8. Test evidence

* Unit and attack tests (`TestAccount*` in `accounts_accept_test.go`) inside the full Go gateway module run: [first run, 2 schema tests failed and were fixed](../../HistoryTest/runs/2026-11-17_091233Z_gateway_7435590/RUN.md), [pass](../../HistoryTest/runs/2026-11-17_091524Z_gateway_babbfc1/RUN.md).
* Real gateway and real account service, 14 of 14: [run](../../HistoryTest/runs/2026-11-17_091705Z_accounts_babbfc1/RUN.md).
* `govulncheck` with the pinned toolchain, no vulnerabilities: [run](../../HistoryTest/runs/2026-11-17_091716Z_gateway_babbfc1/RUN.md).
