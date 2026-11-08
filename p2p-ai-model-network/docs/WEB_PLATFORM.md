# Web platform guide (frontend + API)

Location: `p2p-ai-model-network/web` (Next 16, React 19, Tailwind 4, `node:sqlite`; Node 26 in the image and CI, Node >= 22.15 still runs with the scrypt fallback).

## 1. Overview
ChatGPT/Claude/Grok-style chat with per-project chats and settings, stage/ETA streaming, an admin console
(4 clusters, peers, model slots, users, usage, audit) and a regular-user view (chat, projects, join-the-network,
usage, API keys, Getting started). OpenAI- and Ollama-compatible APIs for agents; tool calls are returned to the client, never executed server-side.
API clients can apply a project's instructions with the `X-P2P-Project` header (docs/features/project-instructions.md).
Public pages: `/` and `/support` (how to contribute compute, docs/features/support-page.md); new accounts start on `/app/welcome`
(docs/features/onboarding.md).

## 2. Quick start (non-experts)
1. `cd p2p-ai-model-network/web && npm install`
2. Copy `.env.example` to `.env`; set `ADMIN_EMAIL` and a long `ADMIN_PASSWORD` (required in production).
3. `npm run dev` (or `npm run build` then `node .next/standalone/server.js`), open http://localhost:3000.
4. Sign in as admin, or register (if `ALLOW_REGISTRATION=true`). Ask a question in **Chat**.
5. **Join network**: enroll a machine, copy the one-time `p2p_peer_...` token and run the shown command on that machine.
   An admin approves the peer; each peer may serve at most 2 models.
6. **API keys**: create a `p2p_sk_...` key and point any OpenAI/Ollama client at `https://YOUR-GATEWAY/v1` or `/api`.

## 3. How it works
Peers sit in 4 clusters (edge, standard, heavy, frontier tiers). A request is admitted (quota check), routed up the
cluster ladder, payloads are zstd-compressed (brotli fallback, bomb-guarded), and progress (stage, ETA, tokens)
streams over SSE. Engine: `ENGINE_MODE=simulated` or real Ollama via `OLLAMA_URL`. Peers heartbeat to `/api/gateway/heartbeat`.

## 4. Usage metering and caps
Standard LLM metrics: prompt + completion tokens; weighted = prompt + completion x completion_weight.
Defaults per user: 200k tokens/month, 200 requests/day, 2 concurrent; configurable per user (admin) and globally
(`/api/settings`). Admins are unlimited (flood-guarded). Exceeding a cap returns HTTP 429.

## 5. Security
Controls: Argon2id password hashing (old scrypt hashes upgraded at sign-in, docs/features/password-hashing.md), optional TOTP two-factor authentication (docs/features/mfa.md), hashed session/API-key/peer tokens (CWE-916, ASVS V2/V3); CSRF header + Origin
check on cookie mutations (CWE-352); zod validation and body-size limit (CWE-20); role checks server-side on every
route (CWE-862, IDOR tests); per-IP/user rate limits (CWE-770); CSP, HSTS, X-Frame-Options, nosniff, Referrer/Permissions
policy (OWASP headers); audit log (NIST AU). Behind a proxy set `TRUST_PROXY=true`, otherwise all clients share one IP bucket.
CSP: per-request nonces, no `unsafe-inline` scripts (docs/features/content-security-policy.md). Health: `/api/health` (liveness) and `/api/health/inference` (readiness). `node:sqlite`: kept as an accepted risk (ADR-018 in docs/DECISIONS.md).
Compliance requires formal assessment; this is not a certification.

## 6. Tests
`npm run typecheck`, `npm run lint`, `npm run build`, `npm test` (93 unit), `npm run test:e2e` (16 Playwright; run `npx playwright install chromium` once and build first).

## 7. Troubleshooting
- 429 on login in tests/proxies: set `TRUST_PROXY` or wait a minute.
- Cannot sign in in production: `ADMIN_EMAIL`/`ADMIN_PASSWORD` must be set; `COOKIE_SECURE=true` needs HTTPS.
- `node:sqlite` warning on Node 22: harmless; set `NODE_NO_WARNINGS=1` (Node 26 prints none).
