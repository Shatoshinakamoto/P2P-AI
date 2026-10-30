# Operator GUI plan

**Implemented (all four languages):** `GET /admin` serves a dependency-free page (CSP `default-src 'self'; frame-ancestors 'none'`, no inline scripts).
The admin key is entered in the page and held in memory only. It shows cluster/node status, usage, and supports key create/revoke and manual rebalance.

**Planned**
1. Config wizard: generates `.env` from a form (clusters, VRAM minimums, quotas, TLS), validating with the same rules as `validate()`.
2. Visual cluster map: tiers climbing to apex plus the distributed cluster, node health and inflight load.
3. Live job view using `/v1/jobs/{id}` and SSE progress comments.
4. Simplification: presets (home lab, small team, public) that set limits and routing mode.
