# Web app: Content-Security-Policy with per-request nonces

## Overview
The web app (`P2P-AI-Web/TypeScript`) sends a Content-Security-Policy (CSP) on every response. Until
2026-11-08 the policy was static and had to allow `script-src 'unsafe-inline'`, because Next.js puts inline
bootstrap scripts into every page. That meant an HTML-injection bug would have become a working XSS.

Now every page request gets a fresh random **nonce**. Only scripts and `<style>` blocks that carry this
request's nonce run. An injected `<script>` or an inline event handler (`onerror="..."`) is blocked.

## How it works

```mermaid
sequenceDiagram
  participant B as Browser
  participant P as src/proxy.ts
  participant R as Page render (Next.js)
  B->>P: GET /app
  P->>P: nonce = 16 random bytes (Web Crypto CSPRNG)
  P->>R: request + Content-Security-Policy header with 'nonce-...'
  R->>R: Next.js reads the nonce from the request CSP and stamps it on its own <script>/<style> tags
  R-->>B: HTML + the same Content-Security-Policy header
  B->>B: runs only scripts with the nonce (and the chunks they load, 'strict-dynamic')
```

| File | Role |
|---|---|
| `P2P-AI-Web/TypeScript/src/lib/csp.ts` | Builds the policies. `makeNonce()`, `pageCsp(nonce, dev)`, `NON_PAGE_CSP`. |
| `P2P-AI-Web/TypeScript/src/proxy.ts` | Next.js 16 proxy (formerly "middleware"). Runs on page requests only (matcher excludes `/api/`, `/_next/static`, `/_next/image`, files with an extension and router prefetches). |
| `P2P-AI-Web/TypeScript/src/app/layout.tsx` | Calls `connection()` so every page renders per request. A page pre-rendered at build time cannot carry a nonce. |
| `P2P-AI-Web/TypeScript/next.config.ts` | Shared headers for every response (nosniff, X-Frame-Options, HSTS, ...) and the deny-all CSP for `/api/*` and `/_next/static/*`. |

### The page policy (production)

```
default-src 'self';
script-src 'self' 'nonce-<random>' 'strict-dynamic';
style-src 'self' 'nonce-<random>';
style-src-attr 'unsafe-inline';
img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self';
frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none';
worker-src 'self' blob:; manifest-src 'self'
```

`next dev` adds `'unsafe-eval'` and `ws: wss:` (React debug stacks and hot reload) and keeps `'unsafe-inline'`
for styles, because the dev server injects styles without the nonce. None of that is in a production build.

### API and asset policy

`default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`. API responses are JSON and
never meant to be documents; this stops any script if one is ever opened as one.

## How it is secure
| Threat | Control | Reference |
|---|---|---|
| Stored or reflected XSS through HTML injection | No `'unsafe-inline'` for scripts; nonce required; inline event handlers blocked. React escaping stays the first line of defense. | CWE-79, OWASP ASVS V3.4 / V14.4.3, NIST SP 800-53 SI-10 |
| Guessing the nonce | 128 bits from `crypto.getRandomValues`, new for every request | CWE-330, CWE-338 |
| Client chooses its own nonce or policy | The proxy overwrites the request's `Content-Security-Policy` and `x-nonce` headers; covered by an e2e test | CWE-807 |
| Header injection through the nonce | `pageCsp` accepts only the exact base64 format and throws otherwise | CWE-113 |
| Clickjacking | `frame-ancestors 'none'` + `X-Frame-Options: DENY` | CWE-1021 |
| `<base>` or form hijack, plugins | `base-uri 'self'`, `form-action 'self'`, `object-src 'none'` | CWE-693 |

These are engineering controls, not a compliance certification.

## How to use it
Nothing to configure. To check a running instance:

```bash
curl -sI http://127.0.0.1:3000/login | grep -i content-security-policy   # nonce changes on each call
curl -sI http://127.0.0.1:3000/api/health | grep -i content-security-policy  # default-src 'none'
```

When adding code:
* Do not add inline `<script>` tags or `dangerouslySetInnerHTML`. If a third-party script is ever needed, use
  `next/script` with the nonce from `(await headers()).get("x-nonce")`.
* `style={{ ... }}` props are fine (they become `style` attributes, allowed by `style-src-attr`).
* A new page needs nothing special; the root layout makes every page dynamic.

## Dependencies
| Name | Version | Purpose | CVE check |
|---|---|---|---|
| next | 16.4.3 (lockfile) | Proxy, nonce stamping | No new dependency. `npm audit` was run on 2026-11-08 (see SECURITY-LOG). |

## Limitations and known risks
* **`style-src-attr 'unsafe-inline'`** (accepted risk): React renders the progress bars' width and height as
  `style` attributes. Attribute styles cannot run script; the residual risk is CSS-only UI redress through
  injected attributes. Removing it means replacing those three `style` props with CSS custom properties set
  from script. Logged in [SECURITY-LOG.md](../SECURITY-LOG.md).
* **Every page is rendered per request.** No static HTML caching for pages. The pages are small and
  authenticated anyway; API routes were already dynamic.
* **Prefetch requests skip the proxy.** They return React Server Component payloads, not documents.
* **No CSP reporting endpoint yet.** `TODO(security)`: add `report-to` with a rate-limited collector so
  violations in the field are visible.
* Public files in `public/` (CSV samples) get the common headers but no CSP; they are not HTML.

## Troubleshooting
| Symptom | Cause / fix |
|---|---|
| Page blank, console says `Refused to execute inline script` | The page was pre-rendered without a nonce. Make sure the route is under the root layout (it calls `connection()`), or call `connection()` in that page. |
| A new third-party `<script>` is blocked | Pass the nonce: `<Script nonce={(await headers()).get("x-nonce") ?? undefined} ... />`, and review the third party first. |
| Styles missing in `next dev` only | Expected to work: dev allows inline styles. If not, clear `.next` and restart. |
| Two `Content-Security-Policy` headers on a page | Something else (a reverse proxy) adds one; browsers enforce both. Remove the outer one or make it identical. |
