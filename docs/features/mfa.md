# Web app: two-factor authentication (authenticator app, passkeys, recovery codes)

## Overview
Web accounts can turn on two-factor authentication (MFA) with any standard authenticator app (Aegis,
Google Authenticator, Microsoft Authenticator, 1Password, ...). After that, the password alone no longer signs
the account in: sign-in also needs the 6-digit code from the app, or one of ten single-use recovery codes.
Operators can require MFA for every admin (`MFA_REQUIRE_ADMIN=true`).

Since 2026-12-07 a web account can also use **passkeys** (WebAuthn: the device's PIN, fingerprint or face, or a
security key) as its second step, beside or instead of the authenticator app. A passkey answer is bound to this web
app's address by the browser, so a phishing site cannot relay it the way it can relay a 6-digit code. Passkeys are
offered when the operator sets `WEB_WEBAUTHN_ORIGIN`. See [Passkeys](#passkeys-webauthn-2026-12-07).

## How it works

```mermaid
sequenceDiagram
  participant B as Browser
  participant W as Web app
  B->>W: POST /api/auth/login {email, password}
  alt account has MFA on
    W-->>B: {mfaRequired: true, challenge}  (no cookie)
    B->>W: POST /api/auth/mfa/verify {challenge, code}
    W-->>B: session cookie + CSRF token
  else no MFA
    W-->>B: session cookie + CSRF token (unchanged)
  end
```

| Route | Who | What |
|---|---|---|
| `POST /api/auth/login` | anyone | Unchanged without MFA. With MFA: `{mfaRequired, challenge, methods}` and no session; `methods` lists `totp`, `passkey`, `recovery` as available to the account. |
| `POST /api/auth/mfa/verify` `{challenge, code}` | anyone with a live challenge | `code` = 6 digits or a recovery code. Sets the session like a normal login. |
| `GET /api/auth/mfa` | signed in | `{enabled, totp, pending, enabledAt, recoveryCodesLeft, available, passkeys, passkeysAvailable}`; `enabled` = any factor, `passkeys` = names and dates only |
| `POST /api/auth/mfa/setup` `{password}` | browser session | New secret: `{secret, otpauthUri, algorithm, digits, period}`, shown once. |
| `POST /api/auth/mfa/enable` `{code}` | browser session | Confirms the app, turns MFA on, returns 10 recovery codes once, signs out other sessions. |
| `POST /api/auth/mfa/disable` `{password, code}` | browser session | Turns MFA off (code or recovery code), signs out other sessions. |
| `POST /api/auth/mfa/recovery-codes` `{password, code}` | browser session | New recovery codes; the old ones stop working. |
| `POST /api/auth/mfa/passkeys/options` `{password}` | browser session | Options for `navigator.credentials.create` (adding a passkey). 503 without `WEB_WEBAUTHN_ORIGIN`. |
| `POST /api/auth/mfa/passkeys` `{credential, name?}` | browser session | Stores the passkey after the checks below; the first factor of an account also returns 10 recovery codes once and signs out other sessions. |
| `DELETE /api/auth/mfa/passkeys/{id}` `{password, code}` | browser session | Removes one passkey (`code` = authenticator or recovery code); with no factor left, MFA is off. |
| `POST /api/auth/mfa/passkey-options` `{challenge}` | anyone with a live challenge | Options for `navigator.credentials.get`, this account's passkeys only. |
| `POST /api/auth/mfa/verify` `{challenge, passkey}` | anyone with a live challenge | Second step with the browser's passkey answer instead of a code. |
| `PATCH /api/users/{id}` `{resetMfa: true}` | admin | Removes another user's MFA (lost phone and codes) and signs them out everywhere. Not for one's own account. |

UI: **Security** page (`/app/security`) for setup, turning off and new recovery codes; a second step on the
sign-in page; a "2FA" badge and **Reset 2FA** button on *Users & caps*; a banner for admins when
`MFA_REQUIRE_ADMIN=true` and MFA is off.

Storage (`P2P-AI-Web/TypeScript/src/lib/db.ts`): `user_mfa` (sealed seed, algorithm, `enabled_at`, `last_step`),
`mfa_recovery_codes` (SHA-256 only), `mfa_challenges` (SHA-256 of the token, expiry, attempts).

TOTP details (`P2P-AI-Web/TypeScript/src/lib/totp.ts`): RFC 6238, 6 digits, 30 seconds, one step of clock drift either side,
160-bit secret. Checked against the RFC 6238 and RFC 4226 test vectors.

## Passkeys (WebAuthn, 2026-12-07)

```mermaid
sequenceDiagram
  participant B as Browser + authenticator
  participant W as Web app
  Note over B,W: add (Security page, signed in)
  B->>W: POST /api/auth/mfa/passkeys/options {password}
  W-->>B: challenge, rp {id}, user handle, allowed algorithms
  B->>B: navigator.credentials.create (PIN / biometric)
  B->>W: POST /api/auth/mfa/passkeys {credential, name}
  Note over B,W: sign in
  B->>W: POST /api/auth/login {email, password}
  W-->>B: {mfaRequired, challenge, methods: [passkey, ...]}
  B->>W: POST /api/auth/mfa/passkey-options {challenge}
  W-->>B: challenge bound to this sign-in, allowCredentials
  B->>B: navigator.credentials.get (PIN / biometric)
  B->>W: POST /api/auth/mfa/verify {challenge, passkey}
  W-->>B: session cookie + CSRF token
```

* Verifier: `P2P-AI-Web/TypeScript/src/lib/webauthn.ts`, a port of the account service's checks
  (`P2P-AI-Gateways/Go/internal/accounts/webauthn.go`), so both accept and refuse the same answers. Ceremonies and
  storage: `src/lib/passkeys.ts`; browser side: `src/lib/passkey-client.ts`; UI: Security page and the sign-in page's
  **Use a passkey** button.
* Storage: `user_passkeys` (credential id, SPKI public key, algorithm, sign count, name, synced flag, dates; nothing
  secret, so no data key is needed) and `webauthn_challenges` (one live challenge per user and ceremony).
* A passkey counts as MFA everywhere the authenticator app does (sign-in, `MFA_REQUIRE_ADMIN`, the 2FA badge). An
  account can have both, or only passkeys; recovery codes exist while any factor does. **Reset 2FA** removes passkeys
  too. Turning the authenticator app off keeps the passkeys.
* At most 10 passkeys per account. Attestation is `none` (no vendor tracking); user verification is required.

## How it is secure
| Threat | Control | Reference |
|---|---|---|
| Stolen or guessed password | Second factor required for MFA accounts; optional policy for all admins | NIST SP 800-63B AAL2, SP 800-53 IA-2(1), IA-2(2), CWE-308 |
| Code guessing | 5 wrong codes per user per 15 min, 5 per challenge, challenge lives 5 min; per-IP limit on `/verify` | CWE-307, NIST AC-7, ASVS V2.2.1 |
| Code replay | A code's time step must be newer than the last accepted one (compare-and-set); replays are audited | ASVS V2.8.4/V2.8.5, CWE-294 |
| Seed theft from a database copy | Seeds AES-256-GCM sealed, bound to the user id; data key kept outside the database | NIST SC-28, CWE-311/312 |
| Recovery code theft from a database copy | 80-bit random codes stored as SHA-256 only; single use | CWE-256, ASVS V2.5.1 |
| Session fixation | A fresh session id is created after the second factor | CWE-384, ASVS V3.2.1 |
| Leaked API key or stolen session switching MFA off | MFA changes need a browser session plus the password again (and a code to turn off) | ASVS V2.5.x, V3.7.1 |
| Other logged-in devices after MFA change | Enable and disable sign out all other sessions | ASVS V3.3.3 |
| Account enumeration | One generic error for every challenge or code failure | CWE-204 |
| Phishing proxy relaying the second step | Passkeys: the browser signs the page's origin; the server accepts only `WEB_WEBAUTHN_ORIGIN` and SHA-256 of its host as RP ID; framed pages refused | NIST SP 800-63B verifier-impersonation resistance, WebAuthn §7.2, CWE-346, CWE-1021 |
| Passkey answer replay | 32-byte CSPRNG challenge per ceremony, single use, 5 minutes, bound to the sign-in it was made for; sign count compare-and-set | CWE-294, CWE-362, NIST IA-2(8) |
| Cloned authenticator | A sign count that does not grow is refused and audited (`passkey_clone_suspected`) | WebAuthn §6.1.1, CWE-294 |
| Weak or unexpected keys | ES256, Ed25519 and RS256 with RSA ≥ 3072 only; EC points imported through OpenSSL (on-curve check); user verification required | NIST SP 800-131A, CWE-327, CWE-326 |
| Hostile CBOR / oversized answers | Bounded reader: definite lengths, depth 8, 64 items per container, lengths checked against the bytes left; closed request shapes with size caps | CWE-400, CWE-125, CWE-20 |
| Stripping MFA with a stolen session and password | Removing a passkey needs the password **and** a code; adding one needs the browser session and the password | ASVS V2.5, NIST IA-2(1) |
| Data key lost or changed | Seeds become unreadable and verification fails closed; recovery codes (independent of the key) still work; an admin can reset | CWE-636 |

Algorithm choice: HMAC-SHA-1 is the default because authenticator apps implement it interoperably (RFC 6238
default; some apps ignore other algorithms and silently show wrong codes). HMAC-SHA-1 is still an approved MAC
under NIST SP 800-131A Rev. 2, and SHA-1's collision weakness does not affect HMAC. The project standard bans
SHA-1 "for security"; this is a recorded conflict between that rule and interoperability. Set
`MFA_TOTP_ALGORITHM=SHA256` if all your users' apps support it (applies to new enrollments).

These are engineering controls, not a compliance certification.

## How to use it
Operator:
1. Set a data key (`WEB_DATA_KEY` or `WEB_DATA_KEY_FILE`, see [configuration/web-env.md](../configuration/web-env.md)).
   Without it the Security page says MFA is not available.
2. Sign in as the admin and turn MFA on under **Security**.
3. Then set `MFA_REQUIRE_ADMIN=true` and restart. Admin APIs now return 403 `mfa_required` for any admin
   without MFA (the banner links to the Security page).

User: **Security** -> password -> **Set up** -> add the key to the app -> type the code -> **Turn on** ->
store the ten recovery codes somewhere safe.

API clients (`curl`, scripts) that sign in with a password must handle the second step:
```bash
c=$(curl -s -c jar -H 'content-type: application/json' -d '{"email":"me@example.org","password":"..."}' https://web.example/api/auth/login)
# {"mfaRequired":true,"challenge":"..."}
curl -s -c jar -H 'content-type: application/json' -d "{\"challenge\":\"$(echo "$c" | jq -r .challenge)\",\"code\":\"123456\"}" https://web.example/api/auth/mfa/verify
```
Programmatic access should use web API keys (`p2p_sk_...`) instead; they are created from an MFA-protected
session and are not asked for a code.

## Dependencies
None added (Node `crypto`, `node:sqlite`; the browser's Web Authentication API). A WebAuthn library was not added:
the checks are a port of the account service's standard-library verifier (CLAUDE.md section 2).

## Limitations and known risks
* **TOTP is phishable.** A real-time phishing proxy can relay a code. Passkeys resist that (closed 2026-12-07, see
  [Passkeys](#passkeys-webauthn-2026-12-07)); users who need phishing resistance should add a passkey and turn the
  authenticator app off. Recovery codes stay phishable by nature; keep them offline.
* **Passkeys need `WEB_WEBAUTHN_ORIGIN`** and a secure page (https, or `http://localhost` for local tests). A web app
  reached under several host names can offer passkeys on one of them only.
* **Windows Hello / phone passkeys not tried yet** on a real device; the cloud browser test uses Chromium's virtual
  authenticator. Check once on the owner's PC.
* **No QR code.** The setup screen shows the key and an `otpauth://` link; most apps accept either. A QR code
  needs a renderer (a dependency or a small encoder) and was left out.
* **API keys bypass the second factor** by design (they are a separate credential). Revoke them when MFA is
  reset for an account. With `MFA_REQUIRE_ADMIN=true`, admin API keys still only work for admins who have MFA on.
* Throttle counters are in memory: they reset on restart and are per web process.
* Losing the data key makes every enrolled authenticator useless; users need a recovery code or an admin reset.

## Troubleshooting
| Symptom | Fix |
|---|---|
| "MFA is not available on this server" | Set `WEB_DATA_KEY` / `WEB_DATA_KEY_FILE` and restart. |
| Codes always rejected | Phone clock wrong (enable automatic time), or the app ignored `algorithm=SHA256`; re-enroll with the default. |
| "Invalid or expired code" right after a correct code | The same code (time step) was already used; wait for the next one. |
| Admin pages say MFA is required | `MFA_REQUIRE_ADMIN=true`; turn MFA on under Security. |
| "Passkeys are not available on this server" | Set `WEB_WEBAUTHN_ORIGIN` to the exact https origin users open and restart. |
| Passkey prompt never appears | The page is not a secure context, or the address differs from `WEB_WEBAUTHN_ORIGIN` (other host name or port). |
| "The passkey could not be verified" | The origin or host name does not match, the device did not verify the user (no PIN set), or the challenge expired; try again. |
| User lost phone and codes | An admin uses **Reset 2FA** on *Users & caps*; the user signs in with the password and enrolls again. |

## Test evidence
* Passkeys (2026-12-07): `HistoryTest/runs/2026-12-07_071844Z_web_482f1e0` (unit, 182/182 incl. `tests/unit/passkeys.test.ts`)
  and `HistoryTest/runs/2026-12-07_071931Z_web_482f1e0` (browser, 21/21 incl. `tests/e2e/passkeys.spec.ts` with a
  Chromium virtual authenticator). `HistoryTest/runs/2026-12-07_071911Z_web_482f1e0` is marked invalid (browser path
  not exported; nothing ran).
