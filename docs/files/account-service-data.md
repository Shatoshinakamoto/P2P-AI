# Account service data folder (`ACCOUNTS_DATA_DIR`)

What reads and writes these files: only `p2p-accounts` ([command](../commands/p2p-accounts.md),
[feature](../features/account-service.md)). Added 2026-11-17 for ADR-030 phase A1, at Pheonix's request.

| File | Format | Contents | Made |
|---|---|---|---|
| `accounts.json` | JSON, version 1 | accounts, sessions, revocations of the last 24 h | first start; rewritten atomically on each change |
| `signing.key` | one line, base64 of 32 bytes | Ed25519 seed that signs access tokens | first start, from the CSPRNG |
| `pairwise.key` | one line, base64 of 32 bytes | HMAC key for per-gateway user ids | first start, from the CSPRNG |
| `.tmp-*` | any | short-lived file during an atomic write | removed at once |

Permissions: the folder must be 0700 and every file 0600. Anything looser stops start-up.
On Windows, where these bits do not exist, the service checks each file's access list (DACL) instead: access may be
allowed only to the account running the service, SYSTEM and Administrators (the rule OpenSSH for Windows uses for
private keys). A folder the service creates, and every file it writes, gets a protected DACL for the running account
and SYSTEM only. An operator-written `admin.key` or hub key inherits its folder's DACL, so keep it in a folder only
you can open (for example under `%USERPROFILE%`); a share or an "Everyone" entry stops start-up.

## `accounts.json`

```json
{
 "version": 1,
 "accounts": [{"id": "acct_<26 base32>", "email": "person@example.org", "name": "Person",
   "hash": "pbkdf2-sha256$600000$<salt b64>$<hash b64>", "created": 1800000000, "last_login": 0, "disabled": false,
   "totp": "<base32, only when on>", "totp_pending": "<during setup>", "totp_last_step": 0, "must_change": true,
   "passkeys": [{"id": "<credential id, base64url>", "public_key": "<SubjectPublicKeyInfo DER, base64url>", "alg": -7,
     "sign_count": 0, "synced": true, "name": "phone", "created": 1800000000, "last_used": 0}]}],
 "sessions": [{"id": "ses_<16 base32>", "account_id": "acct_...", "client": "p2p-ai-ide", "device": "laptop",
   "created": 1800000000, "last_used": 1800000000, "expires": 1802592000, "digest": "<sha256 hex of refresh token>",
   "retired": ["<sha256 hex of earlier refresh tokens, at most 16>"], "scopes": ["chat", "account"]}],
 "revocations": [{"account_id": "acct_...", "at": 1800000000}]
}
```

Unknown fields, duplicate ids or emails, bad ids and sessions of missing accounts are refused on load. So are
passkeys with a bad or duplicate credential id, a public key that does not parse, an algorithm other than -7 (ES256),
-8 (EdDSA) or -257 (RS256 with RSA 3072+), or more than 10 per account. Passkeys hold only public keys: a copy of the
file cannot sign anyone in with them.

## Security

* `signing.key` lets anyone mint tokens that gateways will accept (from A2 on). `pairwise.key` links per-gateway ids
  back to accounts. Both are as sensitive as the admin key. Never commit them, copy them into images or log them.
* `accounts.json` holds password hashes and TOTP secrets. It is not encrypted by the service, so put the folder on an
  encrypted disk and give it its own backup policy (NIST SC-28, MP-4).
* Do not edit the files by hand while the service runs: the service holds the state in memory and its next write
  replaces your edit.
* Back up all three files together. A restore from an older backup brings back sessions that had ended since. After
  a restore, ask people to sign out of other sessions, or delete the `sessions` array before starting.
* Changes to this layout need the maintainer's approval. Record each change in this page and in the
  [security log](../SECURITY-LOG.md).
