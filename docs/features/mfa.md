# Web app: two-factor authentication (TOTP + recovery codes)

## Overview
Web accounts can turn on two-factor authentication (MFA) with any standard authenticator app (Aegis,
Google Authenticator, Microsoft Authenticator, 1Password, ...). After that, the password alone no longer signs
the account in: sign-in also needs the 6-digit code from the app, or one of ten single-use recovery codes.
Operators can require MFA for every admin (`MFA_REQUIRE_ADMIN=true`).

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
| `POST /api/auth/login` | anyone | Unchanged without MFA. With MFA: `{mfaRequired, challenge}` and no session. |
| `POST /api/auth/mfa/verify` `{challenge, code}` | anyone with a live challenge | `code` = 6 digits or a recovery code. Sets the session like a normal login. |
| `GET /api/auth/mfa` | signed in | `{enabled, pending, enabledAt, recoveryCodesLeft, available}` |
| `POST /api/auth/mfa/setup` `{password}` | browser session | New secret: `{secret, otpauthUri, algorithm, digits, period}`, shown once. |
| `POST /api/auth/mfa/enable` `{code}` | browser session | Confirms the app, turns MFA on, returns 10 recovery codes once, signs out other sessions. |
| `POST /api/auth/mfa/disable` `{password, code}` | browser session | Turns MFA off (code or recovery code), signs out other sessions. |
| `POST /api/auth/mfa/recovery-codes` `{password, code}` | browser session | New recovery codes; the old ones stop working. |
| `PATCH /api/users/{id}` `{resetMfa: true}` | admin | Removes another user's MFA (lost phone and codes) and signs them out everywhere. Not for one's own account. |

UI: **Security** page (`/app/security`) for setup, turning off and new recovery codes; a second step on the
sign-in page; a "2FA" badge and **Reset 2FA** button on *Users & caps*; a banner for admins when
`MFA_REQUIRE_ADMIN=true` and MFA is off.

Storage (`P2P-AI-Web/TypeScript/src/lib/db.ts`): `user_mfa` (sealed seed, algorithm, `enabled_at`, `last_step`),
`mfa_recovery_codes` (SHA-256 only), `mfa_challenges` (SHA-256 of the token, expiry, attempts).

TOTP details (`P2P-AI-Web/TypeScript/src/lib/totp.ts`): RFC 6238, 6 digits, 30 seconds, one step of clock drift either side,
160-bit secret. Checked against the RFC 6238 and RFC 4226 test vectors.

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
None added (Node `crypto`).

## Limitations and known risks
* **TOTP is phishable.** A real-time phishing proxy can relay a code. WebAuthn/passkeys would resist that
  (AAL3-capable). `TODO(security)`: add WebAuthn as a second method. The universal account service has passkeys
  since 2026-11-17 ([account-service.md](account-service.md#passkeys-webauthn)); this web app gets them when it signs in
  through the account service (phase A3) or by its own build.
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
| User lost phone and codes | An admin uses **Reset 2FA** on *Users & caps*; the user signs in with the password and enrolls again. |
