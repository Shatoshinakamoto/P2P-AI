# Model catalog file (`GATEWAY_MODEL_CATALOG_FILE`)

## What it is

This file is the operator's allow-list of the models a gateway may serve. Each model is pinned
to one SHA-256 digest, and the file names the registry hosts models may come from. The gateway
reads it once at start: `LoadModelCatalog` in `P2P-AI-Gateways/Go/internal/gateway/models_catalog.go`,
and the same rules in the decentralized gateway's base library (`decentralized/gateway-core/src/model_catalog.ts`; the
Python and Rust gateways were removed with ADR-031).
How it is used: [features/model-catalog.md](../features/model-catalog.md).

- **Location:** any path the gateway can read, for example `/etc/p2p-ai/models.json`. Mount it
  read-only in Compose. Nothing in the repository ships one: digests must come from models you
  checked yourself.
- **Read by:** the Go, Python, TypeScript and Rust gateways, at start-up. One file serves all four.
  To change it, edit the file and restart the gateway.
- **Absent (variable empty):** the catalog rules are off, and models are routed by name as before.

## Format

The file is JSON (UTF-8), at most 1 MiB, with no comments; this page documents it instead.
Unknown keys are errors. The Python and Rust gateways also refuse a repeated key and a `null` for
`vram_gb` or `auto_provision`; the Go and TypeScript gateways take the last value of a repeated key
and treat `null` as absent. Write each key once and leave out what you do not set, and every
gateway reads the file the same way.

```json
{
  "version": 1,
  "allowed_sources": ["registry.ollama.ai", "hf.co"],
  "models": [
    {"name": "llama3.2:1b", "digest": "sha256:<64 hex from /api/tags>", "vram_gb": 1.6, "auto_provision": true},
    {"name": "hf.co/<org>/<repo>:Q4_K_M", "digest": "sha256:<64 hex>"}
  ]
}
```

| Key | Type | Required | Allowed values | Meaning |
|---|---|---|---|---|
| `version` | integer | yes | `1` | format version |
| `allowed_sources` | list of host names | no (default `["registry.ollama.ai"]`) | 1-32 DNS names with a dot; no scheme, port or IP | registry hosts models may come from |
| `models` | list | yes | 1-1024 entries | the allow-list |
| `models[].name` | string | yes | Ollama reference `[host/][namespace/]model[:tag]`, lower-case path, tag `[A-Za-z0-9._-]`, no `..` | the name clients use; `:latest` and no tag are the same model; each name once |
| `models[].digest` | string | yes | `sha256:` + 64 lower-case hex, or the 64 hex alone | the model's identity (Ollama manifest digest, as `/api/tags` shows it) |
| `models[].vram_gb` | number | no | 0-4096 | memory the scheduler reserves for it (unless `GATEWAY_MODEL_VRAM_GB` sizes it) |
| `models[].licence` | string | no | a registry licence id (25, `internal/licence`) or an SPDX expression of them | the model's declared licence; empty means `unknown` for the licence gate ([features/licence-routing.md](../features/licence-routing.md)) |
| `models[].manifest[]` | list | no | at most 256 units of `{id, declared, source?, scope?, optional?}`; `scope` one of `model`, `adapter`, `dataset`, `index`, `merged-component`, `pool-member` | D31 runtime licence manifest: every unit must fit the request's licence set. `optional: true` (LIC-10, added 2026-12-05) lets the unit be left out instead, only with `GATEWAY_LICENCE_POOLS=true` and on nodes listing `licence_pool_v1`; leave it `false` (required, stricter) unless the model really runs without that unit |
| `models[].auto_provision` | boolean | no (`false`) | | with `GATEWAY_MODEL_AUTO_PROVISION=true`, the Go gateway may ask an attached node to pull and load it. The other gateways accept the key and show it on the admin route, but have no attached nodes, so it does nothing there |

The registry host of a name is its first path segment when that segment contains a dot
(`hf.co/org/repo:q4` comes from `hf.co`). Otherwise the name comes from `registry.ollama.ai`. Every
entry's host must be in `allowed_sources`.

## Entries

The file is site-specific, so the repository has no entries to explain. For each entry you add,
record in your change system why it is there, who asked for it, the date, and where the digest was
checked (machine and command).

## Changing it safely

1. Get the digest from a machine you trust: `curl -s http://127.0.0.1:11434/api/tags`. Never copy
   a digest from a chat message or an unverified web page.
2. Have a second person review the change (the model name, the digest, and any new source host).
   Every new source host widens where nodes may download from.
3. Keep the file owned by root or the deploy user, mode `0644` or `0600`. The gateway refuses a
   file that group or others can write (on Windows, protect it with an ACL).
4. Restart the gateway, then check `GET /v1/admin/models/catalog`.
5. To withdraw a model, remove its entry and restart. Requests for it get 404 at once.

## Risks of misconfiguration

- **A wrong digest** means no node can serve the model: explain shows "differs from the catalog".
  This fails safe.
- **A broad `allowed_sources`**, for example a host where anyone can publish, lets an
  `auto_provision` entry make nodes download from it. The digest still has to match, but keep the
  list short.
- **`auto_provision` on large models** makes nodes download many gigabytes when a user asks for the
  model. Mark only models you want nodes to fetch on demand.
- **A writable file** would let anyone with that access change what the network serves. The
  gateway refuses group/other-writable files, but the owner account must also be protected.
- **No license field (yet).** The catalog does not record a model's license, so routing cannot tell an Apache-2.0
  model from a non-commercial one. Licenses also differ inside one family: Qwen2.5 7B is Apache-2.0 while 3B is the
  non-commercial Qwen Research license. [ADR-056](../DECISIONS.md) (proposed) adds `license`, `license_bits` and
  `training_data` per entry, pinned to the digest, and enforces a per-project license policy
  ([brainstorm/14](../brainstorm/20-license-aware-routing.md)). Until then, review licenses by hand before listing a
  model on a shared or commercial network.
