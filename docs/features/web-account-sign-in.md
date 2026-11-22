# Website: sign in with a P2P-AI account (ADR-030 phase A3, web)

Status: built 2026-11-22 on branch `claude/project-thread-2jylpu`. Design: [universal-accounts-design.md](universal-accounts-design.md).
Related: [account-service.md](account-service.md) (the home), [gateway-universal-accounts.md](gateway-universal-accounts.md)
(the gateway side), settings in [../configuration/web-env.md](../configuration/web-env.md).

## 1. Overview
The website (`P2P-AI-Web/TypeScript`) can offer **"Sign in with a P2P-AI account"** next to its own e-mail and
password form. A person who already has an account at an account service (their "home", `cmd/p2p-accounts`) signs in
there, and the website:

- creates a local website user for them the first time (no local password, role `user`), or finds the one it made before;
- sends their chats to the gateway with **their own short-lived account token** (audience = the gateway's
  `GATEWAY_ID`, scope `chat`) instead of the website's shared key or a per-user gateway key, so the gateway meters and
  limits each person on their own account key;
- ends the session at the home when they sign out.

It is off unless the operator sets all four `WEB_ACCOUNTS_*` settings and a `WEB_DATA_KEY`.

## 2. How it works
```mermaid
sequenceDiagram
  participant B as Browser
  participant W as Website
  participant H as Account service (home)
  participant G as Gateway
  B->>W: GET /api/auth/account/start
  W-->>B: 302 to H/authorize (state, PKCE S256, scope "account chat") + state cookie
  B->>H: sign-in page (password, TOTP or passkey)
  H-->>B: 302 to W/api/auth/account/callback?code&state
  B->>W: callback (state cookie)
  W->>H: POST /token (code, verifier, resource=home)
  W->>H: GET /v1/me (account token)
  W-->>B: session cookie, 302 /app or /app/welcome
  B->>W: POST /api/chat
  W->>H: POST /token (refresh, resource=GATEWAY_ID, scope chat)  [cached ~4 min]
  W->>G: chat with the account's gateway token
```

Components:

| Part | File | Role |
|---|---|---|
| Module | `src/lib/universal-accounts.ts` | Settings, login start/finish, links, gateway tokens, sign-out |
| Routes | `src/app/api/auth/account/route.ts`, `start/route.ts`, `callback/route.ts` | `{enabled, host}`; redirect to the home; finish and start a session |
| Chat hook | `src/lib/gateway.ts` (`completionKey`) | Account users get an account gateway token |
| Sign-out | `src/app/api/auth/logout/route.ts` | Revokes the refresh token at the home |
| Login page | `src/app/login/page.tsx` | The button and fixed error messages (`?account_error=<code>`) |

Two tables are created on first use: `account_logins` (state hash, sealed PKCE verifier, expiry; one row per started
sign-in, 10 minutes) and `account_links` (local user, home, account id, sealed refresh token; one account per user).

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Login CSRF / a forged callback | 256-bit `state` from the CSPRNG, bound to an HttpOnly, SameSite=Lax cookie on `/api/auth/account`, compared in constant time | RFC 6749 10.12, CWE-352 |
| Code interception | PKCE S256 with a 256-bit verifier, stored sealed (AES-256-GCM, AAD bound to the state hash) | RFC 7636, CWE-319 |
| Replayed callback | The login row is deleted before the code is spent; expired rows refuse | CWE-294 |
| SSRF / open redirect | The website only talks to the configured home; `redirect: "error"`; 10 s timeout; 64 KiB answer cap | CWE-918, CWE-601, CWE-400 |
| Wrong profile | `/v1/me` must return the account the token was issued for; markup is stripped from the name | CWE-345, CWE-79 |
| Account takeover by e-mail | A home account never joins an existing local password user with the same e-mail (409 `account_email_taken`); linking is ADR-030 A6 | CWE-287 |
| Privilege escalation | New users always get role `user`; the password hash `!account` is no valid hash, so no password sign-in | CWE-269 |
| Stolen database | Refresh tokens sealed with `WEB_DATA_KEY`, AAD bound to the user id (a swapped row fails to open) | NIST SC-28, CWE-312 |
| Refresh-token reuse race | One refresh per user at a time (single flight); the rotated token is stored before use | CWE-362 |
| Session that ended at the home | A refused refresh (4xx) ends all of that person's website sessions (401 `account_signin_expired`); a 429 ("busy") does not | CWE-613 |
| Sign-out | Revokes the refresh token at the home (best effort) | CWE-613 |
| Plain HTTP | Settings must be `https://`; `http://` only for `127.0.0.1` / `[::1]` (**INSECURE — DEV ONLY**) | CWE-319, NIST SC-8 |
| Rate abuse | `/api/auth/account/start` allows 20 per minute per client | CWE-770 |
| Log injection / leaks | Errors map to a fixed code list; no token or value is logged; audit lines `register_account`, `login_account`, `account_session_ended` | CWE-117, CWE-532, NIST AU-2 |

## 4. How to use it
1. At the home, register the website as a web client with its exact callback:
   `ACCOUNTS_WEB_CLIENTS=p2p-web=https://app.example.org/api/auth/account/callback` ([p2p-accounts](../commands/p2p-accounts.md)).
2. Turn on account tokens at the gateway the website uses (`GATEWAY_ACCOUNTS_ACCEPT=on`, `GATEWAY_ACCOUNTS_HOMES`, a unique
   `GATEWAY_ID`; see [gateway-universal-accounts.md](gateway-universal-accounts.md), or `setup.sh --accounts-homes` for a volunteer gateway).
3. Set the website's environment (Compose passes these names straight through):
   ```bash
   WEB_DATA_KEY_FILE=/run/secrets/web_data_key
   WEB_ACCOUNTS_HOME=https://accounts.example.org
   WEB_ACCOUNTS_CLIENT_ID=p2p-web
   WEB_ACCOUNTS_REDIRECT_URL=https://app.example.org/api/auth/account/callback
   WEB_ACCOUNTS_GATEWAY_ID=gw-example-1        # the gateway's GATEWAY_ID
   ```
4. Restart the website. The login page shows "Sign in with a P2P-AI account (accounts.example.org)".

Local test (**INSECURE — DEV ONLY**): `http://127.0.0.1:<port>` works for both the home and the callback. Open the
website as `http://127.0.0.1:3000`, not `localhost`, so the state cookie belongs to the callback's host.
`scripts/web_accounts_e2e.py` sets all of this up on loopback ([commands/web-accounts-e2e.md](../commands/web-accounts-e2e.md)).

## 5. Dependencies
No new packages. Uses Node's built-in `crypto`, `fetch` and `node:sqlite`, the existing `secretbox.ts` (AES-256-GCM)
and `auth.ts` sessions. The account service and gateway are this repository's Go code (Go 1.27.4 toolchain).
CVE check: no dependency added or changed, so nothing new to check (2026-11-22).

## 6. Limitations and known risks
- Model runs through the gateway (`gatewayRun` in `src/lib/gateway.ts`, which the chat, generate and completions routes
  use) carry the account token. Artifacts and experimental features still use the per-user or shared gateway key.
- No linking of an existing local password user to a home account yet (A6). Such a person keeps their password sign-in.
- One home per website. Several homes are left for later.
- When the home is unreachable, account users cannot chat (fail closed). Password users are unaffected.
- The website's session (default 7 days) can outlive the home session until the next chat refreshes a token. Ending the
  session at the home ends the website session at that point. Keep `SESSION_TTL_SEC` short.
- The home's per-IP limit (20 credential calls a minute) is shared by all of the website's users, because the website
  calls from one address. Busy answers come back as 503 `accounts_busy`. Tokens are cached for about 4 minutes to keep the
  call rate low. A larger site needs the home to raise its limit for the website's address.

## 7. Troubleshooting
| Symptom | Cause / fix |
|---|---|
| No account button | One of the four settings or `WEB_DATA_KEY` is missing or invalid; the log says `[universal-accounts] off: <reason>` |
| Home says "unknown app or return address" | `WEB_ACCOUNTS_CLIENT_ID` / `WEB_ACCOUNTS_REDIRECT_URL` differ from the home's `ACCOUNTS_WEB_CLIENTS` entry |
| `account_error=account_state` | The sign-in took over 10 minutes, was opened on another host name (localhost vs 127.0.0.1), or the link was reused |
| `account_error=account_password_change` | The operator gave a one-time password; pick your own at the home (IDE or desktop app) first |
| `account_error=account_email_taken` | A password user with that e-mail already exists here; sign in with the password |
| Chat answers 401 `account_signin_expired` | The session ended at the home (signed out elsewhere, ended on the sessions list); sign in again |
| Chat answers 503 `accounts_busy` | The home rate-limited the website; try again in a minute |
| Chat answers 401 from the gateway | The gateway does not accept this home, or `WEB_ACCOUNTS_GATEWAY_ID` is not its `GATEWAY_ID` |

## 8. Test evidence
- Unit (26 tests in `tests/unit/universal-accounts.test.ts`, whole website suite 152/152):
  [HistoryTest/runs/2026-11-22_015622Z_web_c4c9408](../../HistoryTest/runs/2026-11-22_015622Z_web_c4c9408/RUN.md)
- Account service loopback web client tests: [HistoryTest/runs/2026-11-22_015640Z_accounts_c4c9408](../../HistoryTest/runs/2026-11-22_015640Z_accounts_c4c9408/RUN.md)
- Real end-to-end (account service + gateway + built website, 21 checks + build, all pass):
  [HistoryTest/runs/2026-11-22_015651Z_web_c4c9408](../../HistoryTest/runs/2026-11-22_015651Z_web_c4c9408/RUN.md);
  the first attempt (19/22, harness issues, kept as `fail`): [HistoryTest/runs/2026-11-22_015300Z_web_c4c9408](../../HistoryTest/runs/2026-11-22_015300Z_web_c4c9408/RUN.md)
