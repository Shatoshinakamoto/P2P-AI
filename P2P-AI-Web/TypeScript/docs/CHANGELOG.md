# Web changelog

## 2026-11-01 - Auth and quota hardening

### Changed (breaking defaults)
- Registration is closed by default (`ALLOW_REGISTRATION` must be exactly `true`).
- Removed built-in dev admin credentials; the bootstrap admin needs explicit `ADMIN_EMAIL`/`ADMIN_PASSWORD`, is one-time (only when no admin exists), requires 12+ characters and rejects placeholders.
- Invalid default caps now fail closed (503); `0` no longer means unlimited; `unlimited` must be written explicitly.

### Added
- Same-origin enforcement for login/register/logout; malformed or `null` Origin is a 403 instead of a 500.
- Login throttle counts failed attempts only and resets on success.
- Per-user session cap (10); `destroyUserSessions`.
- Atomic quota reservation (`reserveQuota`) so concurrent requests cannot exceed daily/monthly caps; failed meter writes stay counted.
- Rate limiter rejects invalid configuration instead of allowing everything.
- Settings API accepts `registration_open` (`true`/`false`) and `unlimited` for default caps.
- `tests/unit/security.test.ts` (adversarial tests), `docs/SECURITY.md`, `docs/TEST_RESULTS.md`.

### Security
- Upgraded zod to 4.6.7 (GHSA-mrhx-c7xc-m3w5); production audit is clean.

### Fixed
- Stale README "default credentials" section.
