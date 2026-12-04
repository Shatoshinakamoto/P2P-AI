# decentralized/web

The mobile-first React web app the decentralized gateway serves: sign-in with an email account or an API key, Chat, Projects, Experimental, More (getting started, account, usage, connect an app, lend your computer, about) and, for admin keys, Admin (with accounts, API keys and the audit log)
(own nodes, attach-a-node details, federation, other gateways, recommendations).

* Quick start: `node decentralized/run.mjs setup` builds it; `node decentralized/run.mjs start` serves it on http://127.0.0.1:8180.
* By hand: `npm ci && npm run build && npm test`. `npm run dev` runs Vite with `/v1` proxied to 127.0.0.1:8080.
* Phone-width browser check: `node scripts/phone-check.mjs ./shots` (needs Playwright's Chromium).
* Design, security (CSP, text-only rendering, key storage) and dependencies: [docs/features/decentralized-web.md](../../docs/features/decentralized-web.md).
