# Web test results (2026-11-01, Windows, Node via local toolchain)

| Command | Result |
|---|---|
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm test` (vitest) | 46 passed (11 existing + 35 in `tests/unit/security.test.ts`) |
| `npm run build` | pass |
| `npx playwright test` (simulated engine, tests/e2e) | 13 passed |
| `npm audit --omit=dev` | 0 vulnerabilities after zod 4.6.7 upgrade (re-ran typecheck, lint, 46 vitest, build, 13 Playwright: all pass). Full audit: dev-tooling findings remain |

Not run: `tests/live` (needs a real gateway/nodes), migration/reset tests (none exist), multi-process concurrency (limits are per process).
Security tests use random throwaway passwords generated at run time; the Playwright config keeps its pre-existing test-only admin fixture on an isolated temp database.
