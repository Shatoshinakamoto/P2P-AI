# Web platform security: accounts, sessions, quotas

Scope: `p2p-ai-model-network/web` only. Referenced controls (ASVS, CWE, NIST) guided design; this is not a compliance assessment.

## Account lifecycle

| Topic | Behaviour | Code |
|---|---|---|
| Password hashing | scrypt (N=2^15, r=8, p=1), 16-byte random salt per hash, `timingSafeEqual` compare; malformed stored hashes never verify | `src/lib/crypto.ts` |
| Registration | **Closed by default.** Open only when `ALLOW_REGISTRATION=true` (initial value) or an admin sets `registration_open` to `true` | `config.ts`, `db.ts`, `api/auth/register` |
| Roles | Registration always inserts `role='user'`; request body fields and email/name text are ignored. Only an admin can change a role (`PATCH /api/users/:id`); admins cannot demote/disable themselves | `api/auth/register`, `api/users/[id]` |
| Bootstrap admin | `ADMIN_EMAIL` + `ADMIN_PASSWORD` must both be set explicitly (no built-in defaults in any mode). Created **only if no admin exists**, never modifies/promotes an existing account, requires 12+ chars, rejects documented placeholders, writes a `bootstrap_admin` audit entry. Remove the variables after first start | `seed.ts` `bootstrapAdmin` |
| Login | Generic `401 bad_credentials` for unknown user / wrong password / disabled user; a real scrypt verification runs in every case (timing). Per-account throttle: 8 *failed* attempts per 15 min then `429` (successful login resets); per-IP limit 20 req/min | `api/auth/login`, `ratelimit.ts` |
| Sessions | 256-bit random token; only its SHA-256 is stored; server-side expiry (`SESSION_TTL_SEC`, default 7 d); max 10 live sessions per user (oldest evicted); revoked by logout, user disable, or deletion | `auth.ts` |
| Cookies | `HttpOnly; SameSite=Lax; Path=/`, `Secure` when `COOKIE_SECURE` (defaults to true in production). **INSECURE - DEV/TEST ONLY:** `COOKIE_SECURE=false` | `auth.ts`, `config.ts` |
| CSRF | Cookie sessions need an `Origin` equal to `Host` (when present; malformed/`null` is rejected) plus the session-bound `x-csrf-token` (constant-time compare). Bearer API keys are not cookie-bound. Login, register and logout also enforce same-origin | `http.ts` |

## Quotas and rate limits (fail closed)

- Admins are explicitly unlimited (`getLimits().unlimited === true`, still flood-limited to 600 chat req/min). Regular users use per-user overrides or the defaults in settings (`default_monthly_token_cap`, `default_daily_request_cap`, `default_max_concurrent`). A default is a non-negative integer or the literal `unlimited`; **`0` blocks**, and any other value makes requests fail with `503 limit_misconfigured`, never unlimited.
- Rate limiter/concurrency gate reject NaN/negative limits and non-positive windows (`503`).
- Admission (`reserveQuota`) checks caps *and* reserves in-flight requests/tokens in one synchronous step, so concurrent requests cannot jointly exceed a cap; reservations are released in a `finally` even if metering fails.
- DB errors while reading usage propagate as `500` (never success/unlimited). If the meter write fails, the request errors and the usage stays counted in memory against the cap until restart.
- Settings API ignores invalid values instead of storing them.

## Limitations / accepted risks

- Rate limiter, concurrency gate, reservations and the login throttle are per process (in memory); multi-instance deployments need a shared store. Restart clears throttles and in-memory unmetered usage.
- Without `TRUST_PROXY=true` all clients share one IP bucket (`direct`); behind a proxy set it and make sure the proxy overwrites `X-Forwarded-For`.
- A completion generator that is created but never iterated would hold its reservation until restart (routes always iterate or cancel).
- Per-account throttling lets an attacker slow a known victim's login (lockout trade-off); the window is 15 minutes.
- Registration reveals whether an email exists (`409`) when registration is open.
- Password parameters are scrypt N=2^15; raise N in `crypto.ts` (stored N is honoured) for stronger hashing.
- No password-change/reset endpoint or MFA exists yet.
- No migration/reset tooling exists: the schema is `CREATE TABLE IF NOT EXISTS` on start; no migration tests were run.
- Dependencies: zod upgraded 3.25 -> 4.6.7 to fix GHSA-mrhx-c7xc-m3w5 (memory exhaustion validating oversized constrained collections, affected <4.6.6). `npm audit --omit=dev` (2026-11-01, live): 0 vulnerabilities. Full `npm audit` still lists dev-only tooling findings (minimatch, postcss <=8.5.22 via build/lint chain); not runtime dependencies, left out of scope.

## Verify

```
npm run typecheck && npm run lint && npm test && npm run build && npx playwright test
npm audit --omit=dev
```
