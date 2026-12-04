# Changelog

## 2026-12-03 - Local mirror in P2P-AI, registry fixes, routing studio (P2P-AI Pass 7)

### Added
- This repository's files now also live in P2P-AI at `P2P-AI-Private/`, as a working mirror. It was imported from `P2P-AI-Private-main.zip` (P2P-AI commit `bcbec64`). See [../LOCAL-MIRROR.md](../LOCAL-MIRROR.md) for provenance, the sync-back steps and the rule to remove it before P2P-AI goes public.
- `master/web` **routing studio** (`src/routing.ts`, `src/pages/RoutingStudio.tsx`, new "Routing" tab). It is a dry run of P2P-AI's brainstorm 08 section 4 (proposed ADR-045) and makes no network calls:
  - engine lanes per role over every Ollama / NEXUS combination;
  - eight strategies;
  - the edge to distributed (tier 4) ladder;
  - expected cost, latency and P(solved) per strategy;
  - the best start rung;
  - a till-solved rounds calculator;
  - a strictly validated profile JSON.
- Tests: `tests/routing.test.ts`, `tests/RoutingStudio.test.tsx` (web 70/70); `registry/tests/client_ip.test.ts`, `registry/tests/protocol_pin.test.ts` (registry 34/34).

- Tests: [HistoryTest/runs/2026-12-03_233030Z_master-registry_df710fd](../HistoryTest/runs/2026-12-03_233030Z_master-registry_df710fd/RUN.md) (registry 34/34), [HistoryTest/runs/2026-12-03_233132Z_master-web_df710fd](../HistoryTest/runs/2026-12-03_233132Z_master-web_df710fd/RUN.md) (web 70/70).

### Changed
- `master/PROTOCOL_PIN` moves to P2P-AI `0a0ef43` (see SECURITY-LOG).
- `master/registry`: forwarded client addresses are believed only from `DIRECTORY_TRUSTED_PROXIES` (new `src/client_ip.ts`). `deploy/compose.yml` sets them, and `quick-registry` gets a fixed address.

### Fixed
- Stuns probe pacing is no longer flushed when 4,096 targets are tracked: old entries age out, otherwise new probes are refused (P7-S2).
- The rendezvous connect budget is no longer cleared at 10,000 sources; an IPv6 /64 counts as one source everywhere (P7-S3).
- The registry refused current adverts that carry tool offers, certificate pins or a dev-orchestrator role (`bad_shape`) because of the old protocol pin.

## 2026-11-21 - The master's Stuns server is the public P2P-AI-Stuns image (ADR-032 phase 4)

### Changed
- `deploy/compose.yml` service `stuns` now builds P2P-AI's `deploy/Dockerfile.stuns` (`p2preach stuns`, a static
  binary on `scratch`) from the operator's checkout, with the same `STUNS_*` settings. This needs P2P-AI at the
  phase 4 commit or later.
- `master_local.py` (native mode) starts `p2preach stuns`, which registers itself, instead of `stun-serve` plus a
  keytool sign-up. The dead-server refusal check still uses keytool.

### Removed
- `deploy/Dockerfile.stuns` and `master/local/stuns-entrypoint.mjs` (the Node.js register loop): replaced by the
  public command. Node.js no longer runs in the Stuns container.

- Tests: [HistoryTest/runs/2026-11-21_182317Z_master-stuns_cfb30ed](../HistoryTest/runs/2026-11-21_182317Z_master-stuns_cfb30ed/RUN.md) (cloud, 0 failed).

## 2026-11-21 - Master hub: real client addresses behind the tunnel

### Changed
- `deploy/compose.yml`: fixed subnet (`MASTER_SUBNET`) and fixed addresses for the tunnel containers; the hub
  believes `CF-Connecting-IP` only from them (`GATEWAY_TRUSTED_PROXIES`, public gateway 519889a), so its per-IP
  limits count real clients. Tests: [HistoryTest/runs/2026-11-21_161401Z_master-proxy_10f4cad](../HistoryTest/runs/2026-11-21_161401Z_master-proxy_10f4cad/RUN.md) (20 passed, 0 failed).

## 2026-11-21 - Compose deploy of the master with a Cloudflare Tunnel (ADR-032 phase 3)

### Added
- `deploy/compose.yml`: root hub (`federation-hub`, open joining, own sharing switch off), registry, profile
  `stuns` (a self-registering P2P-AI-Stuns container), profiles `tunnel` (named Cloudflare Tunnel) and
  `quick-tunnel` (trycloudflare.com test URLs); `compose.local.yml` for loopback test runs.
  [master-deploy.md](master-deploy.md).
- `deploy/Dockerfile.hub`, `Dockerfile.registry`, `Dockerfile.stuns` (with an optional `build_ca` build secret),
  `master/local/stuns-entrypoint.mjs` (responder + signed registration every 5 minutes).
- `deploy/master-init.sh`: keys, origin TLS, `.env`; the root key stays offline (`--online-cert` installs its
  certificate), `--local-test` makes a TEST root.
- `master_local.py --compose`: the same checks against the containers.
- Registry: `signRegistration` shared by keytool and the Stuns image.
- Tests: [HistoryTest/runs/2026-11-21_155126Z_master-compose_cdd7b5c](../HistoryTest/runs/2026-11-21_155126Z_master-compose_cdd7b5c/RUN.md) (59 passed, 0 failed, cloud).

## 2026-11-21 - Master registry and local test run (ADR-032 phase 3)

### Added
- `master/`: copies of P2P-AI `decentralized/directory` (now `master/registry`) and `decentralized/web` at public
  commit 29eced7, with `SOURCE.md`, `LICENSE`, `NOTICE`; the public protocol is fetched at the pinned commit by
  `master/scripts/sync_protocol.sh` and not copied (M4).
- Registry: `POST /v1/stuns/register` (signed sign-up, listed only after a live STUN probe; project keys only unless
  `REGISTRY_STUNS_OPEN=true`), `GET /v1/stuns` and `GET /v1/gateways` (lists signed by the online key, root-signed
  certificate), `keytool` (keys, certificate, registration, list check). [master-registry.md](master-registry.md).
- `master/local/master_local.py`: local test run of the whole master layout (registry, Stuns, root hub, a sharing,
  an opted-out and a dormant gateway, nodes with and without `serve_master`). [local-test-run.md](local-test-run.md).
- `scripts/history_test.py` (copy of P2P-AI's recorder) and `HistoryTest/`.
- Tests: [HistoryTest/runs/2026-11-21_153224Z_master-local_eb8fab4](../HistoryTest/runs/2026-11-21_153224Z_master-local_eb8fab4/RUN.md) (38 passed, 0 failed, cloud).
