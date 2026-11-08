# Operator GUI plan

**Implemented (all four languages):** `GET /admin` serves a dependency-free page with no inline scripts. The admin key is entered in the page. It shows cluster/node status, usage, and supports key create/revoke and manual rebalance.

**Implemented (Go gateway, 2026-11-08):** items 1 to 4 below, plus node approval controls, a strict CSP (`default-src 'none'`), the key in page memory only with a 15-minute idle sign-out, and a deny-by-default guard on every `/v1/admin/*` path. See `docs/features/gateway-admin-gui.md` in the repository root.

1. Config wizard: generates `.env` from a form (clusters, VRAM minimums, quotas, TLS), validating with the same rules as `validate()`. *Go: done (`/v1/admin/config/schema`, `/v1/admin/config/validate`).*
2. Visual cluster map: tiers climbing to apex plus the distributed cluster, node health and inflight load. *Go: done.*
3. Live job view using `/v1/jobs/{id}` and SSE progress comments. *Go: done, polling `/v1/admin/jobs` every 2 s.*
4. Simplification: presets (home lab, small team, public) that set limits and routing mode. *Go: done.*

**Planned:** the same page for the Python, Rust and TypeScript gateways; usage charts and an audit log view; jobs across replicas.
