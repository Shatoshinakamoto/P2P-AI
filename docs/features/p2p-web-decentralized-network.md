# P2P-Web: Decentralized network admin page

## 1. Overview
P2P-Web (`P2P-AI-Web/TypeScript`) can use the decentralized gateway (`decentralized/gateway`) as its `GATEWAY_URL`. The admin
page **Decentralized network** (`/app/admin/network`) brings the decentralized web app's operator view into P2P-Web:
this gateway's node counts, other gateways found through discovery (latency, reliability, "new" and "unreliable" labels),
recommendations, the settings an original node needs to attach, and the federation state. With another gateway (the
original Go or TypeScript gateway) the page says the view is not available; nothing else changes.

## 2. How it works
```mermaid
flowchart LR
  b[Admin's browser] -->|GET /api/gateway/network, session cookie| w[P2P-Web server]
  w -->|GET /v1/admin/overview, /v1/admin/recommendations, admin key| g[decentralized gateway]
  w -->|allow-list shaped JSON| b
```
- `src/lib/gateway.ts` `gatewayAdminGet(path)`: GET with the gateway admin key; a 404 returns `null`.
- `src/lib/network-view.ts` `networkView(overview, recs)`: keeps only named fields with checked types; `peerLabel` is the
  same rule as the decentralized web app (under 80% of the last 20 probes answered: "unreliable"; first seen under a day ago: "new").
- `src/app/api/gateway/network/route.ts`: admin-only; `{enabled:false}` without `GATEWAY_URL`, `{enabled:true, available:false}` for a gateway without the routes.
- `src/app/app/admin/network/page.tsx`: the page, phone-first; linked in the admin menu.

## 3. How it is secure
- Admin role checked on the server for every request, and admin MFA when `MFA_REQUIRE_ADMIN` is on (NIST AC-3, AC-6, CWE-602).
- The gateway admin key stays on the P2P-Web server; the live check fails if it appears in the page (CWE-522, CWE-200).
- The gateway's JSON is shaped through an allow-list: unknown fields (for example node names or peer endpoints) are dropped,
  strings are cut (ids 64, titles 200, errors 200, reasons 1000) and lists capped (200 peers, 100 recommendations, 20 steps)
  (CWE-20, CWE-400, OWASP API3:2023).
- The gateway path is a fixed route in the code, never from the request (CWE-918). React renders all text as text (CWE-79).
- Read-only: approving or dismissing recommendations stays in the decentralized gateway's own app.

## 4. How to use it
1. Start a decentralized gateway (`node decentralized/run.mjs start`).
2. Start P2P-Web with `GATEWAY_URL=http://127.0.0.1:8180` and `GATEWAY_ADMIN_KEY` from your secrets store.
3. Sign in as an admin and open **Decentralized network** in the admin menu.
4. Prove it end to end: `cd P2P-AI-Web/TypeScript && npx next build`, then `node decentralized/run.mjs check-web`.

## 5. Dependencies
No new dependencies. The check uses Playwright's Chromium already used by the project's browser checks.

## 6. Limitations and known risks
- Read-only view; recommendation approval is not ported.
- Project files, memory and search from the decentralized gateway are not shown in P2P-Web: P2P-Web has its own project model
  (database-backed instructions and settings), and the two are not merged.
- Live discovery with several public gateways is not tested on one machine (loopback and private addresses are refused by design).

## 7. Troubleshooting
| You see | Cause | Fix |
|---|---|---|
| "does not offer the network view" | `GATEWAY_URL` is an original Go or TypeScript gateway | point it at a decentralized gateway |
| "Gateway returned 502" | gateway unreachable or the admin key is wrong | check `GATEWAY_URL` and `GATEWAY_ADMIN_KEY` |
| `check-web` exits 2 | P2P-Web or the gateway is not built | `npx next build` in `P2P-AI-Web/TypeScript`, `node decentralized/run.mjs setup` |

## 8. Test evidence
See the HistoryTest runs linked in the pull request that added this page (`p2p-web` unit tests and `decentralized-interop` check-web).
