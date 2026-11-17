# Accounts on the decentralized gateway (`DGW_ACCOUNTS`)

## 1. Overview
People can sign in to the decentralized web app with an email address and a password, as in P2P-Web, instead of pasting
an API key. Accounts are optional and off by default. With sign-up **closed** (the default) the operator creates accounts
under **Admin > Accounts** and hands out a one-time password; with sign-up **open** anyone who can reach the gateway may
register. Each person can change their password and turn on two-step sign-in (an authenticator app code) under
**More > Account**. API keys keep working exactly as before, for apps and for the operator.

## 2. How it works
```mermaid
flowchart LR
  b[Browser] -->|POST /v1/accounts/login email, password, code| g[gateway: AccountStore]
  g -->|session token dgs_...| b
  b -->|Authorization: Bearer dgs_...| a[gateway auth]
  a -->|the account's own user key| r[chat, usage, projects, quotas: unchanged]
```
- `decentralized/gateway/src/accounts.ts`: the account store (file `DGW_ACCOUNTS_FILE`), password hashing, sessions, TOTP.
- `src/account_routes.ts`: the HTTP routes. `src/dgateway.ts` overrides `auth()`: a `dgs_` session token resolves to the
  account's own **user** key in the base key store, so rate limits, monthly caps, usage, projects, the OpenAI and Ollama
  APIs and the audit trail treat a signed-in person exactly like that key. The key's secret is thrown away at creation:
  nobody, not even the operator, sees it.
- Web app: the sign-in screen offers **Email**, **Create account** (only when open) and **API key**; `src/pages/Account.tsx`
  (More > Account) and `src/pages/AdminAccounts.tsx` (Admin > Accounts).

| Route | Who | What |
|---|---|---|
| `GET /v1/accounts/config` | anyone | `{enabled, signup}` |
| `POST /v1/accounts/register` | anyone, when open | `{email, password, name?}` → 201 |
| `POST /v1/accounts/login` | anyone | `{email, password, code?}` → `{token, expires_in, account}`; 401 `totp_required` asks for the code |
| `GET /v1/accounts/me`, `POST /v1/accounts/logout` | session | profile; end this session |
| `POST /v1/accounts/password` | session | `{current, new}`; ends the account's other sessions |
| `POST /v1/accounts/totp/setup`, `/enable {code}`, `/disable {password, code}` | session | two-step sign-in |
| `GET/POST /v1/admin/accounts`, `POST /v1/admin/accounts/<id>/disable` or `/enable`, `DELETE /v1/admin/accounts/<id>` | operator | list, create (one-time password returned once), disable, delete (also deletes the key and its projects) |

All routes answer 404 while `DGW_ACCOUNTS` is off.

## 3. How it is secure
| Threat | Control | Reference |
|---|---|---|
| Stolen accounts file | scrypt N=2^17, r=8, p=1, or with `DGW_ACCOUNTS_HASH=pbkdf2` PBKDF2-HMAC-SHA-256 with 600000 iterations (FIPS deployments, SP 800-132); 16-byte salt per password; a stored PBKDF2 count outside 1000-10000000 is refused on load; file `0600`, atomic writes; checked on load (damaged or group-readable stops start-up) | CWE-916, CWE-759, CWE-732, CWE-636, SP 800-63B 5.1.1.2 |
| Guessing passwords | 5 failures in 15 min lock the account 15 min; the gateway's per-IP lockout counts them too; optional TOTP | CWE-307, NIST AC-7, IA-2(1) |
| Finding out who has an account | sign-in gives one answer for unknown email, wrong password and disabled account, and does the same hashing work for each | CWE-204, CWE-208 |
| Memory exhaustion via sign-in floods | at most 2 password hashes at once (each needs 128 MiB); others get 429 | CWE-400 |
| Weak passwords | 10-128 characters, any characters, block-list of common passwords and the email; no composition rules or rotation | SP 800-63B 5.1.1.2 |
| Stolen session | 256-bit random tokens stored only as SHA-256; 60 min idle and 12 h absolute limits; at most 10 per account; all end on password change, disable, delete; sign-out ends it on the server | CWE-613, CWE-330, ASVS V3.3 |
| Replayed authenticator code | each 30-second step accepted once per account; turning TOTP off needs the password and a code | CWE-294, NIST IA-2(1) |
| Privilege escalation | accounts are always role `user`; a session gets 403 on every admin route; an API key cannot use the account routes | CWE-269, CWE-287 |
| Sign-up abuse | closed by default; when open, 5 per IP per hour and `DGW_ACCOUNTS_MAX` in total; each account's key has a monthly token cap | OWASP API6:2023 |
| Secrets in logs | account events (`register`, `login`, `login_failed`, `password_changed`, ...) are logged as JSON lines with the account id and IP only; never the email, password, code or token. Operator account changes go into the admin audit log | CWE-532, NIST AU-2, AU-3 |
| XSS stealing the token | strict CSP with no inline script; React renders all text as text; the token is in `sessionStorage` (or `localStorage` only with "Remember on this device") | CWE-79, CWE-922 |

Sessions use the `Authorization` header, not cookies, so there is no CSRF surface; the trade-off is that script on the page
could read the token, which the strict CSP is there to prevent. Following these practices does not by itself make a
deployment compliant with any framework; that needs an assessment.

## 4. How to use it
Development: `node decentralized/run.mjs start` turns accounts on (sign-up closed). Sign in with the admin key ("API key"),
open **Admin > Accounts**, create an account and give the person the one-time password. `start --signup open` lets anyone
on this machine register.

Production:
```
DGW_ACCOUNTS=on
DGW_ACCOUNTS_FILE=/var/lib/p2p-gateway/accounts.json     # on a volume only the gateway user can read
DGW_ACCOUNTS_SIGNUP=closed                                # or open, with care
DGW_ACCOUNTS_MONTHLY_CAP=200000
GATEWAY_STATE_FILE=/var/lib/p2p-gateway/keys.json         # keep the accounts' keys and usage across restarts
DGW_ACCOUNTS_HASH=pbkdf2                                  # only for FIPS deployments; scrypt is the default
```
Switching `DGW_ACCOUNTS_HASH` is safe at any time: old hashes still verify, and each one is re-hashed with the new
setting at that person's next sign-in (the log shows `"action":"password_rehashed"`).
Put TLS in front: passwords travel in the request body.

## 5. Dependencies
None added: `node:crypto` (scrypt, PBKDF2, CSPRNG, constant-time compare) and the TOTP helpers already in `totp.ts`.

## 6. Limitations and known risks
- scrypt is not a FIPS 140-3 approved password KDF. FIPS deployments set `DGW_ACCOUNTS_HASH=pbkdf2` (added
  2026-11-17) and run Node.js with a FIPS-validated OpenSSL provider (`node --enable-fips`). Choosing PBKDF2 is not by
  itself FIPS compliance; that needs the validated module and an assessment. Accounts that never sign in again keep
  their scrypt hash until they do.
- Sessions live in memory: a restart signs everyone out. Several gateway replicas do not share sessions.
- No password reset by email (the gateway sends no email). The operator can delete and re-create an account, or the
  person signs in and changes the password.
- When sign-up is open, "an account with this email already exists" reveals that an email is registered; sign-up is rate
  limited per IP to bound this.
- If the key store is memory-only (no `GATEWAY_STATE_FILE`), an account gets a fresh key after a restart and its usage for
  the month starts again. If the operator revokes an account's key under API keys, the account gets a new key at its next
  sign-in: use **Disable** to stop an account.
- The accounts file holds TOTP secrets in plain text, protected by file permissions only.

## 7. Troubleshooting
| You see | Cause | Fix |
|---|---|---|
| `DGW_ACCOUNTS_FILE must be an absolute path` | relative or missing path | give an absolute path |
| `accounts file must not be readable by group or others` | permissions | `chmod 600` the file |
| `accounts file has an invalid entry` | the file was edited or damaged | restore it from a backup |
| "the server is busy" on sign-in | two sign-ins are already hashing | try again; it lasts under a second |
| "too many failed sign-ins for this account" | 5 wrong attempts | wait 15 minutes |
| "Your session ended" | idle 60 minutes, 12 h passed, password changed or account disabled | sign in again |

## 8. Test evidence
`decentralized/gateway/tests/accounts.test.ts` and `decentralized/web/tests/Accounts.test.tsx`, and the phone check
(`decentralized/web/scripts/phone-check.mjs`); see the HistoryTest runs linked in the pull request that added accounts.
