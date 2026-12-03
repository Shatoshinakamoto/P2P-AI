# Security log

## 2026-12-03 — Registry: Stuns probe pacing could be flushed; connect budgets and IPv6 sources (P7-S2, P7-S3)
- **Type:** security fix (hardening)
- **CVE / CWE / advisory:** none (found in review). CWE-770, CWE-406, CWE-799; NIST SC-5
- **Severity:** low. Open Stuns sign-up is off by default (`allowKeys` only), and requests are rate limited first. Not deployed; KEV no
- **Affected:** `master/registry/src/stuns.ts`, `rendezvous.ts`, `server.ts`, `client_ip.ts`
- **What changed:**
  - **P7-S2:** the per-target probe pacing map was cleared at 4,096 targets. One signed key re-registering with a new port each time could wipe it and have the registry probe a victim again at once (reflection, CWE-406).
    - Entries older than the 60 s gap are now dropped first.
    - If 4,096 targets really were probed inside one minute, new probes are refused (`probe_busy`, fail closed).
  - **P7-S3:** the same fix for the rendezvous connect budget (idle sources, then the least recently used one; never a clear). An IPv6 /64 now counts as one source for the limiter, the per-source caps and Stuns sign-up (`rateKey`).
- **Why it is secure now:** pacing and budgets survive floods, and memory stays bounded (CWE-770).
- **Verification:** `npm test` in `master/registry` 34/34. The new tests in `master.test.ts` and `rendezvous.test.ts` fail against the old code. Archived: [HistoryTest/runs/2026-12-03_233030Z_master-registry_df710fd](../HistoryTest/runs/2026-12-03_233030Z_master-registry_df710fd/RUN.md).

## 2026-12-03 — Registry: forwarded client address only from the tunnel; protocol pin brought current
- **Type:** security fix
- **CVE / CWE / advisory:** none (found in review, P2P-AI docs/brainstorm/12). CWE-348, CWE-290, CWE-406, CWE-770, CWE-1104
- **Severity:** medium for deploys with `MASTER_TRUST_PROXY_REGISTRY=1` (the documented tunnel setting); not deployed yet; KEV no
- **Affected:** `master/registry/src/{server.ts,main.ts}`, new `src/client_ip.ts`, `deploy/compose.yml`, `docs/master-deploy.md`, `docs/master-registry.md`, `master/PROTOCOL_PIN`
- **What changed:**
  - The registry used the leftmost `X-Forwarded-For` entry from any peer, and Cloudflare appends to a client-sent header. Same finding as P2P-AI's directory, P7-S1.
  - It now believes `CF-Connecting-IP` only from the fixed tunnel addresses. Compose sets `DIRECTORY_TRUSTED_PROXIES` to `MASTER_TUNNEL_IP` and the new fixed `MASTER_QUICK_REGISTRY_IP`.
  - A trust-proxy setting without addresses stops start-up.
  - The limiter evicts its oldest key instead of clearing all keys.
  - `PROTOCOL_PIN` moves from `29eced7` (2026-11-21) to `0a0ef43` (2026-12-03). The old parser refused adverts with `offers.sandbox`, `tls_pin_sha256` or a dev-orchestrator `role` as `bad_shape`, which hid tool-offering gateways and dev-orchestrators from the master's lists.
- **Why it is secure now:** per-source limits and caps count real clients (CWE-348). The parser knows every field the public gateways sign today; all signature, expiry and field rules still apply (CWE-345).
- **Verification:** `npm test` in `master/registry` 34/34 (new `client_ip.test.ts`, `protocol_pin.test.ts`); `master/web` 70/70. Archived: [HistoryTest/runs/2026-12-03_233030Z_master-registry_df710fd](../HistoryTest/runs/2026-12-03_233030Z_master-registry_df710fd/RUN.md), [HistoryTest/runs/2026-12-03_233132Z_master-web_df710fd](../HistoryTest/runs/2026-12-03_233132Z_master-web_df710fd/RUN.md).

## 2026-11-21 — Stuns container: one static binary instead of Node.js
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-1104 (fewer components), CWE-345, CWE-319
- **Severity:** not scored; not deployed, KEV no
- **Affected:** `deploy/compose.yml` (`stuns`), removed `deploy/Dockerfile.stuns` and `master/local/stuns-entrypoint.mjs`
- **What changed:** the Stuns container is now P2P-AI's `scratch` image with `p2preach stuns`: no shell, no Node.js
  runtime or npm tree. The sign-up keeps the same signed format, key file (0600, owned by 10008) and settings. The
  plain-http sign-up to `http://registry:8787` stays allowed only on the private Compose network
  (`MASTER_STUNS_ALLOW_HTTP=1`, INSECURE — DEV ONLY outside one host) and is logged.
- **Why it is secure now:** least functionality and a smaller attack surface (NIST CM-7, CIS Docker 4.3); the same
  signature, replay and probe checks in the registry (NIST SC-8).
- **Verification:** native master run 18/18 and Compose run 17/17 with the new image, container hardening inspected:
  [HistoryTest/runs/2026-11-21_182317Z_master-stuns_cfb30ed](../HistoryTest/runs/2026-11-21_182317Z_master-stuns_cfb30ed/RUN.md).

## 2026-11-21 — Master Compose deploy: no inbound TCP, hardened services, keys off the image
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-250, CWE-798, CWE-526, CWE-732, CWE-319
- **Severity:** not scored; not deployed, KEV no
- **Affected:** `deploy/compose.yml`, `compose.local.yml`, `Dockerfile.hub`, `Dockerfile.registry`, `Dockerfile.stuns`, `master-init.sh`, `master/local/stuns-entrypoint.mjs`
- **What changed:** only the tunnel reaches the hub and registry; only STUN UDP is published. Every service runs as a
  numeric non-root user with read-only root, cap_drop ALL and no-new-privileges. Secrets are 0600 files owned by
  the reading service, never environment values; the origin CA key is deleted after issuing; the root key is never
  made on the server. The master hub runs with GATEWAY_MASTER=off so it can never join itself. cloudflared verifies
  the hub's certificate (origin CA, server name hub).
- **Why it is secure now:** CIS Docker 4.1, 5.3, 5.10, 5.12, 5.13, 5.25, 5.28; NIST SC-7, SC-8, CM-7; SP 800-57 key separation.
- **Accepted risk:** (resolved the same day: the hub now believes CF-Connecting-IP from the two fixed tunnel
  addresses only, GATEWAY_TRUSTED_PROXIES in the public gateway, so per-IP limits count real clients.) The tunnel
  profiles are untested until the live run. `compose.local.yml` turns on REGISTRY_ALLOW_PRIVATE (INSECURE, DEV ONLY,
  loopback ports only).
- **Verification:** [HistoryTest/runs/2026-11-21_155126Z_master-compose_cdd7b5c](../HistoryTest/runs/2026-11-21_155126Z_master-compose_cdd7b5c/RUN.md).

## 2026-11-21 — Master registry: signed Stuns sign-up, probe limits, signed lists
- **Type:** hardening (new component)
- **CVE / CWE / advisory:** none. CWE-345, CWE-347, CWE-294, CWE-918, CWE-406, CWE-770, CWE-732
- **Severity:** not scored; not deployed, KEV no
- **Affected:** `master/registry/src/stuns.ts`, `signed.ts`, `keytool.ts`, `server.ts`, `main.ts`
- **What changed:** Stuns servers sign their registrations (short life, increasing seq); only allow-listed project
  keys may register unless open sign-up is turned on. A server is listed only after one STUN probe with a random
  transaction id, to a resolved address that must be public, at most once per target per minute. Lists are signed
  by an online key whose certificate the offline root key signs (at most 120 days); no online key means 503, never
  an unsigned list. Key files must be 0600.
- **Why it is secure now:** authenticity and replay protection (NIST SC-8, SC-12, SP 800-57 two-level keys), SSRF and
  reflection limits (CWE-918, CWE-406, NIST SC-5), bounded state (CWE-770).
- **Accepted risk:** no revocation list for the online key yet; a stolen online key works until its certificate ends.
  `REGISTRY_ALLOW_PRIVATE=1` exists for local runs only (INSECURE, DEV ONLY; logged).
- **Verification:** `npm test` (20 tests) and the local run, archived in [HistoryTest/runs/2026-11-21_153224Z_master-local_eb8fab4](../HistoryTest/runs/2026-11-21_153224Z_master-local_eb8fab4/RUN.md).
