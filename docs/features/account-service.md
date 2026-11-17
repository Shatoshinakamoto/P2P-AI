# Account service: universal accounts, phase A1 (`p2p-accounts`)

* **Status:** built 2026-11-17 (phase A1 of [universal-accounts-design.md](universal-accounts-design.md), ADR-030).
  Requested by Pheonix, who took the recommended answers to U1-U6 on 2026-11-17.
* **Code:** `P2P-AI-Gateways/Go/internal/accounts/` (package), `P2P-AI-Gateways/Go/cmd/p2p-accounts/` (program).
* **Command reference:** [commands/p2p-accounts.md](../commands/p2p-accounts.md). Data files:
  [files/account-service-data.md](../files/account-service-data.md). Smoke test:
  [commands/account-service-smoke.md](../commands/account-service-smoke.md).
* **Next:** A2a is built: the Go gateway accepts these tokens ([gateway-universal-accounts.md](gateway-universal-accounts.md)). A2b: the hub announces the service's key. A3: sign-in in the apps.

## 1. Overview

`p2p-accounts` is the **home** of universal accounts. It is a small Go program that runs beside a federation hub. It
keeps the accounts, signs people in on its own page, and gives apps short tokens that work at one gateway each.
Gateways do not accept these tokens yet; that comes in phase A2. A1 is the part everything else builds on:

* email + password accounts, with the NIST SP 800-63B rules already used by the TypeScript gateway's accounts, and
  optional two-step sign-in (TOTP);
* a sign-in page that apps open in the system browser (OAuth 2.0 authorization code with PKCE);
* **sessions**: one per signed-in app install (the "devices" of the design), each with a refresh token that changes on
  every use;
* **access tokens**: 5 minutes, one audience (a gateway id, or this service for its own account API), and a different
  user id for each gateway;
* an operator admin API, and an audit log.

## 2. How it works

```mermaid
sequenceDiagram
  participant App as IDE / TandemForge / desktop app
  participant B as System browser
  participant AS as p2p-accounts
  participant G as Gateway (phase A2)
  App->>App: make code_verifier, challenge = SHA-256
  App->>B: open /authorize?client_id&redirect_uri=http://127.0.0.1:PORT/cb&code_challenge&state
  B->>AS: GET /authorize (page + CSRF cookie)
  B->>AS: POST /authorize email, password, [code]
  AS-->>B: 303 to http://127.0.0.1:PORT/cb?code&state&iss
  B-->>App: code (loopback listener)
  App->>AS: POST /token code + code_verifier [+ resource]
  AS-->>App: refresh_token (keychain) [+ access_token]
  App->>AS: POST /token grant_type=refresh_token, resource=gw-id
  AS-->>App: new refresh_token + access_token (aud gw-id, 5 min)
  App->>G: request with Bearer access_token
  G->>AS: GET /v1/keys (once, cached; in A2 the key comes from the hub)
```

### Clients

| Client id | Kind | Redirect allowed |
|---|---|---|
| `p2p-ai-ide`, `tandemforge`, `p2p-desktop`, `p2pai-cli` | built in, native | `http://127.0.0.1:<port>/<path>` or `http://[::1]:<port>/<path>` only (RFC 8252 7.3) |
| set in `ACCOUNTS_WEB_CLIENTS` | web app | one exact `https://` URL each |

### Routes

| Route | Who | What |
|---|---|---|
| `GET /.well-known/oauth-authorization-server` | anyone | RFC 8414 metadata |
| `GET /v1/keys` | anyone | public signing key (JWK, `OKP`/`Ed25519`, `kid`) |
| `GET /v1/config` | anyone | `{signup, issuer}` |
| `GET /authorize`, `POST /authorize` | browser | sign-in page and form; `response_type=code`, `code_challenge_method=S256` required |
| `POST /token` | app | `grant_type=authorization_code` (`code`, `client_id`, `redirect_uri`, `code_verifier`, optional `resource`) or `refresh_token` (`refresh_token`, `client_id`, `resource` required, optional `scope`) |
| `POST /revoke` | app | `token`, `client_id`: sign this app install out (RFC 7009) |
| `POST /v1/register` | anyone, only with `ACCOUNTS_SIGNUP=open` | `{email, password, name?}` → 201 |
| `GET /v1/me` | account token | profile |
| `POST /v1/me/password` | account token | `{current, new}`; ends every other session |
| `POST /v1/me/totp/setup`, `/v1/me/totp/enable {code}`, `/v1/me/totp/disable {password, code}` | account token | two-step sign-in |
| `GET /v1/me/sessions`, `DELETE /v1/me/sessions/{id}` | account token | signed-in app installs; sign one out |
| `GET /v1/admin/accounts`, `POST /v1/admin/accounts {email, name?}` | admin key | list; create with a one-time password (shown once) |
| `POST /v1/admin/accounts/{id}/disable`, `/enable`, `DELETE /v1/admin/accounts/{id}` | admin key | disable (ends all sessions), enable, delete |
| `GET /v1/admin/revocations?since=<unix>` | admin key | accounts whose sessions ended in the last 24 h |
| `PUT /v1/hub/audiences {audiences: [...]}` | hub key (`ACCOUNTS_HUB_KEY_FILE`) | A2b: the gateways the hub lists (at most 256); with `ACCOUNTS_AUDIENCES=hub` only these get tokens |
| `GET /v1/hub/revocations?since=<unix>` | hub key | A2b: `{now, more, revocations: [{aud, sub, at}]}`, one pairwise subject per listed gateway, never the account id ([gateway-universal-accounts.md](gateway-universal-accounts.md) section 9) |
| `GET /healthz` | anyone | `{ok: true}` |

An "account token" is an access token whose audience is the service's own `ACCOUNTS_ISSUER` and whose scope includes
`account`. The app gets one by refreshing with `resource=<issuer>`.

### Access tokens

A JWT access token (RFC 9068 profile) signed with Ed25519: header `{"alg":"EdDSA","typ":"at+jwt","kid"}`, claims
`iss`, `sub`, `aud`, `iat`, `exp`, `jti`, `scope`, `client_id`, and `sid` (only for the account API). `sub` at a
gateway is `u_` + 26 characters of HMAC-SHA-256(pairwise key, account id, gateway id). Scopes: `chat`,
`projects:read`, `projects:write`, `missions`, and `account` (never at a gateway). `accounts.Verify` in the package is
the checker gateways will call in A2.

## 3. How it is secure

| Threat (STRIDE) | Control | Reference |
|---|---|---|
| Code sent to an attacker's page (Spoofing) | Native clients: loopback IP literals only, `localhost` refused; web clients: one exact https URL; a bad client or redirect shows an error page and never redirects | RFC 8252 7.3/8.3, RFC 6749 4.1.2.1, CWE-601 |
| Stolen code used (Spoofing) | PKCE S256 required; code 256-bit, single use (also on a failed try), 60 s, bound to client, redirect and challenge; `iss` in the response | RFC 7636, RFC 9700 2.1.1, RFC 9207, CWE-294 |
| Stolen refresh token (Spoofing) | Rotates on every use; showing any of the last 16 retired tokens ends the whole session and is audited; bound to the client id; stored only as SHA-256 | RFC 9700 4.14.2, CWE-294, CWE-256 |
| Token used elsewhere (Spoofing) | One audience, 5 minutes, issued-at not in the future, lifetime above 10 minutes refused, closed claim set, fixed header (no `alg:none`, no algorithm switch) | RFC 9068, CWE-347, CWE-613 |
| Tracking across gateways (Information disclosure) | Pairwise subject per gateway | OIDC Core 8.1, CWE-359 |
| Password guessing (Spoofing) | 5 failures in 15 min lock the account 15 min; 20 credential requests per IP per minute; same answer and same time for unknown email, wrong password, disabled account | NIST AC-7, CWE-307, CWE-204, CWE-208 |
| Weak or stolen passwords | PBKDF2-HMAC-SHA-256, 600,000 iterations, 16-byte salt (FIPS-approved, SP 800-132); 10-128 characters, block-list, not the email; optional TOTP with replay refusal; operator-made passwords are one-time and open no gateway until changed | SP 800-63B 5.1.1.2, IA-2(1), IA-5(1), CWE-916 |
| CSRF on the sign-in form | Double-submit cookie (HttpOnly, SameSite=Strict, Secure on HTTPS), Origin check, one use | CWE-352, ASVS V4.2.2 |
| XSS / clickjacking on the page | `html/template` encoding; CSP `default-src 'none'; style-src 'self'; form-action 'self' <the one redirect origin>; frame-ancestors 'none'`; `X-Frame-Options: DENY` | CWE-79, CWE-1021 |
| Eavesdropping | HTTPS with TLS 1.2 minimum; HSTS; plain HTTP refused except on loopback with the dev switch | NIST SC-8, SP 800-52, CWE-319 |
| Admin takeover | 32+ character key from a 0600 file, SHA-256 + constant-time compare, failures rate-limited per IP and audited; accounts can never become admins | NIST AC-3, AC-6, CWE-208, CWE-269 |
| Data theft from disk | Data dir 0700, files 0600 checked on open, atomic writes, damaged files stop start-up, tokens only as digests | NIST SC-28, CWE-732, CWE-367, CWE-636 |
| Floods | 16 KiB bodies, server timeouts, bounded code and limiter tables, at most 2 password hashes at once, 20 sessions per account | CWE-400, CWE-770 |
| No record (Repudiation) | JSON audit records for sign-in, failure, lockout, sessions, replay, password, TOTP, admin actions and refusals, with account id, session id, client and IP; never email, password, code or token | NIST AU-2, AU-3, AU-8, CWE-532 |

These are implemented controls, not a compliance assessment. Post-quantum: tokens live 5 minutes, so Ed25519 is fine
for them; ML-DSA (FIPS 204) can be added as a second key type when Go ships it.

## 4. How to use it

```sh
# 1. Owner-only data folder and admin key (32+ characters, never on a command line).
install -d -m 700 /srv/p2p-accounts/data
umask 077; head -c 32 /dev/urandom | base64 > /srv/p2p-accounts/admin.key

# 2. Start it (a real deployment uses TLS; see the command page for every setting).
ACCOUNTS_ISSUER=https://accounts.example.org \
ACCOUNTS_LISTEN=0.0.0.0:8443 \
ACCOUNTS_TLS_CERT=/srv/p2p-accounts/tls/cert.pem ACCOUNTS_TLS_KEY=/srv/p2p-accounts/tls/key.pem \
ACCOUNTS_DATA_DIR=/srv/p2p-accounts/data ACCOUNTS_ADMIN_KEY_FILE=/srv/p2p-accounts/admin.key \
p2p-accounts

# 3. Create an account (the one-time password is in the answer, once).
curl -sS -H "Authorization: Bearer $(cat /srv/p2p-accounts/admin.key)" -H 'Content-Type: application/json' \
  -d '{"email":"person@example.org","name":"Person"}' https://accounts.example.org/v1/admin/accounts
```

An app signs in with the flow in section 2. `scripts/account_service_smoke.py` is a working example of every step.

## 5. Dependencies

Go standard library only (`crypto/pbkdf2`, `crypto/ed25519`, `crypto/hmac`, `crypto/sha256`, `net/http`,
`html/template`, `log/slog`). No new module was added.

CVE check, 2026-11-17: `govulncheck` v1.9.0 (database of 2026-11-11) on `./internal/accounts/` and
`./cmd/p2p-accounts/`:
* with Go 1.27.4, the version the project's images build with: **no vulnerabilities found**;
* with the cloud container's Go 1.26.0, it found **31 standard library vulnerabilities**, fixed in Go 1.26.1 to 1.26.11.

Build this program with Go 1.27.4 or newer (or Go 1.26.11 or newer). See the [security log](../SECURITY-LOG.md).

## 6. Limitations and known risks

* **Audiences** are only checked for format unless `ACCOUNTS_AUDIENCES=hub` (A2b), which limits gateway tokens to the
  gateways the hub beside the service lists. Use `hub` whenever the service runs beside a hub.
* **Revocation times are whole seconds.** A gateway token issued in the same second as a revocation (for example
  right after a password change) is refused for its 5 minutes; the app's next refresh a second later gets a working one.
* **One signing key, no rotation command yet.** Rotation means replacing `signing.key` and restarting; tokens in flight
  then fail within 5 minutes. A2 will publish an old and a new key side by side.
* **Single process.** State is one file and in-memory tables (codes, lockouts, rate limits); run one instance. Lockouts and
  rate limits reset on restart.
* **Lost password**: no email reset yet (there is no mail sender); an operator can delete and recreate the account.
* **TOTP secret is stored as is** in the 0600 state file; protect the data folder like a password database.
* **Sign-up reveals that an email exists** (409); accepted because sign-up is closed by default and limited to 5
  attempts per IP per hour. Sign-in never reveals it.
* Plain HTTP mode is for development only.

## 7. Troubleshooting

| Message | Cause and fix |
|---|---|
| `ACCOUNTS_TLS_CERT and ACCOUNTS_TLS_KEY are required` | Set both, or for a local test set `ACCOUNTS_ALLOW_INSECURE_HTTP=on` with a `127.0.0.1` listener |
| `... must be owner-only (chmod 700)` / `(chmod 600)` | Fix the data folder, state file, key file or admin key file mode |
| `... is damaged` | The state or key file was edited or cut short; restore it from backup. The service will not guess |
| Sign-in page: "unknown app or return address" | The client id is not built in or listed in `ACCOUNTS_WEB_CLIENTS`, or the redirect is not loopback / not the exact registered URL |
| `password_change_required` | The account still has its operator-made one-time password; change it with `POST /v1/me/password` |
| `invalid_grant` after refresh | The session ended (expired, signed out, password changed, disabled, or a replayed refresh token); sign in again |

## 8. Test evidence

* Unit and attack tests, `go test -race`, Go 1.27.4, 12 of 12 test functions: [run](../../HistoryTest/runs/2026-11-17_090141Z_accounts_b09f584/RUN.md).
* Smoke test of the real binary, 25 of 25 checks: [run](../../HistoryTest/runs/2026-11-17_090202Z_accounts_b09f584/RUN.md).
* `govulncheck` with Go 1.27.4, no vulnerabilities: [run](../../HistoryTest/runs/2026-11-17_090215Z_accounts_b09f584/RUN.md). With Go 1.26.0, 31 standard library findings:
  [run](../../HistoryTest/runs/2026-11-17_090229Z_accounts_b09f584/RUN.md).
