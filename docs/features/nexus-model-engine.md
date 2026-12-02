# Go node model engine: NEXUS Engine first, Ollama fallback (ADR-038 E1)

Status: **built 2026-12-01 (phases E1a and E1b), EXPERIMENTAL**. E1a: Go node, Go gateway (display only) and the node
container entrypoint. E1b: the volunteer stack's `compose.nexus.yml` overlay, `setup.sh --nexus` and the desktop app's
**NEXUS Engine in front of Ollama** checkbox (the plan called it "Model engine"; one checkbox was simpler, because the
node already picks the engine by itself).
Plan and decisions: [nexus-network-runtime-plan.md](nexus-network-runtime-plan.md), ADR-038 in
[../DECISIONS.md](../DECISIONS.md). NEXUS Engine is credited in [../../NOTICE](../../NOTICE).

## 1. Overview

A volunteer who runs the [NEXUS Engine](https://github.com/Shatoshinakamoto/nexus-engine) proxy next to their node can
now let the node use it. With `model_engine: auto` (the default) and the Nexus profile token configured, the Go node
sends its inference calls (`run_inference`, `embed` and idle eval jobs) to the Nexus proxy when the proxy answers the
P2P-AI profile handshake, and straight to Ollama when it does not. Nothing changes for a node without Nexus.

Model management (`/api/tags`, `/api/ps`, load, unload, pull, delete) always stays on `ollama_url`: the Nexus profile
does not serve `/api/delete`, and it passes the rest through to Ollama anyway.

## 2. How it works

```mermaid
flowchart LR
  G[Gateway] -- signed run_inference / embed --> N[Go node]
  N -- "handshake every 60 s\nGET /nexus/p2p/profile (Bearer)" --> X[nexus-proxy --profile p2p-ai :11435]
  N -- "inference (Bearer)\n/api/chat /api/generate /api/embed" --> X
  X --> O[Ollama :11434]
  N -- "fallback inference\n+ tags/ps/load/pull/delete" --> O
```

1. At start (before the first capabilities) and then on the heartbeat loop every 60 s, the node calls
   `GET <nexus_url>/nexus/p2p/profile` with the bearer token. Nexus is **in use** only when the answer is exactly
   profile `p2p-ai`, `profile_version` 1, service `nexus-proxy`, an `engine_version` of 1-64 characters from
   `[0-9A-Za-z.+_-]`, and at most 32 `features` of `[a-z0-9_.-]`. Anything else (404 because the profile is off, a
   different service on the port, a wrong token) means "not in use".
2. While Nexus is in use, inference goes to it with the same Ollama-format body; the answer comes back as the same
   NDJSON chunks, so the rest of the node does not change.
3. In `auto`, a Nexus failure **before the first answer chunk** falls back to Ollama for that request. A connection
   error, 401/403 or 5xx (other than 503) also takes Nexus out of use until the next good handshake. A 503 (the
   profile's concurrency cap) or another 4xx (token cap 400, unknown model 404, body cap 413) falls back for that
   request only. A failure after the first chunk ends the request as with Ollama today (the gateway retries).
4. `model_engine: nexus-proxy` sends inference only to Nexus, with no fallback: for operators who want to be sure.
5. The node reports the engine in its capabilities: `model_engine` (`ollama` or `nexus-proxy`), and while Nexus is in
   use `nexus{profile_version, engine_version, features}`. A change re-sends capabilities within a minute. The Go
   gateway validates both strictly and shows `model_engine` and `nexus_version` per node in the admin status
   (`GET /v1/status`, admin key). Routing does not use them yet (that is E5).

Files: `P2P-AI-Nodes/Go/internal/node/nexus_backend.go` (handshake, routing, fallback), `config.go` (keys),
`ollama.go` / `embed.go` / `httpc.go` (calls routed through it), `node.go` (capabilities, start, heartbeat);
`P2P-AI-Gateways/Go/internal/gateway/node_model_engine.go` (parsing), `server.go` (status);
`deploy/node-native-entrypoint.sh` (container variables).

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| `nexus_url` pointed at a metadata service or a remote host | Same NODE-SPEC 10.1 policy as `ollama_url` at config time and on every resolved address at connect time; remote only with `ollama_allow_remote` and https | CWE-918, NIST SC-7 |
| Token leak through config, process list or logs | Token only in a file (`nexus_token_file`, container secret); 32-4096 visible ASCII; never logged, never in capabilities, never in errors (tested) | CWE-798, CWE-532, CWE-214, NIST IA-5 |
| Header injection through the token | Visible-ASCII allow-list, no spaces or line breaks | CWE-113 |
| Token sent to another host | Sent only in the Authorization header to `nexus_url`; redirects are off for every backend client | CWE-522 |
| Another service on the port mistaken for Nexus | Exact handshake values and strict shapes; fail closed to Ollama | CWE-20, CWE-636 |
| Log or admin-UI injection through handshake strings | Allow-listed `engine_version` and feature names, checked by node and gateway | CWE-117, CWE-79 |
| Unproven native runtime serving network traffic | `nexus-runtime` is refused until the ADR-038 parity gate (E3) | ADR-038 X1 |
| A broken proxy slowing every request | Taken out of use on transport errors, 401/403 and 5xx until a good handshake | NIST SC-5 |
| Capability claims widening a node's rights | `model_engine` and `nexus` are display-only on the gateway | NIST AC-6 |

Formal compliance with any standard needs an assessment; these controls follow the project's secure development rules.

## 4. How to use it

Run the NEXUS Engine proxy in its P2P-AI profile (see nexus-engine `docs/features/p2p-ai-profile.md`):

```sh
umask 077
head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' > ~/.p2p-ai/nexus_token
nexus-proxy --profile p2p-ai --p2p-token-file ~/.p2p-ai/nexus_token   # listens on 127.0.0.1:11435
```

Then add to the node's `node.json` (paths relative to the config file are allowed):

```json
{
  "model_engine": "auto",
  "nexus_url": "http://127.0.0.1:11435",
  "nexus_token_file": "nexus_token"
}
```

The node logs `model engine: NEXUS Engine proxy in use (engine <version>)` once the handshake succeeds.

**One click (volunteer stack):** tick **NEXUS Engine in front of Ollama** in the desktop app (group "Models and
Ollama"), or run `deploy/volunteer/setup.sh ... --nexus`. Setup writes `secrets/nexus_token`, pins the nexus-engine
commit in `.env` (`P2P_NEXUS_REF`) and adds `compose.nexus.yml`; the first start builds the NEXUS Engine image (several
minutes). Settings: [../configuration/volunteer-compose.md](../configuration/volunteer-compose.md) ("NEXUS Engine
overlay").

In a container of your own (Go node image), set `P2P_NODE_MODEL_ENGINE`, `P2P_NODE_NEXUS_URL` and `P2P_NODE_NEXUS_TOKEN_FILE`
(a mounted secret); see [../commands/node-entrypoint.md](../commands/node-entrypoint.md).

### Configuration keys (Go node `node.json`)

| Key | Type | Default | Allowed | Required | Description and security impact |
|---|---|---|---|---|---|
| `model_engine` | string | `auto` | `auto`, `ollama`, `nexus-proxy` | no | Where inference goes. `nexus-runtime` is refused (ADR-038 X1). Recommended: `auto`. |
| `nexus_url` | string | `http://127.0.0.1:11435` | `http(s)://host[:port]` under NODE-SPEC 10.1 | no | The Nexus proxy. Keep it local; a remote one needs `ollama_allow_remote` and https. |
| `nexus_token_file` | path | none | readable file with 32-4096 visible ASCII characters | yes for `nexus-proxy` | The profile's bearer token. Must be owner-only; without it `auto` stays on Ollama. |
| `nexus_parity_list` | path | none | the parity pass-list file (format: [../files/nexus-parity-pass-list.md](../files/nexus-parity-pass-list.md)) | no | ADR-038 E3. While Nexus is in use, the node lists its parity-passed models in `nexus.parity_models`. Informational: the gateway re-checks against its own list. A bad file stops the node. |
| `nexus_tls` | object | none | like `ollama_tls` (`ca_file`, `client_cert_file`, `client_key_file`, `pin_sha256`) | no | Trust for an https `nexus_url`; refused on http. |

`ollama_allow_remote` applies to `nexus_url` too. Changes take effect on node restart.

## 5. Dependencies

None added: Go standard library only. The NEXUS Engine proxy is a separate program the volunteer installs (nexus-engine
main, P2P-AI profile version 1).

## 6. Limitations and known risks

- The node assumes the Nexus proxy fronts the same Ollama as `ollama_url`; if not, a model may be missing behind Nexus
  (404), which falls back to Ollama per request in `auto`.
- The profile caps `num_predict` (default 4096); a larger node `max_output_tokens` gets 400 from Nexus and falls back.
  Raise `--p2p-max-tokens` on the proxy to match.
- The gateway does not route by engine yet (E5).
- The volunteer overlay needs `NEXUS_ALLOW_REMOTE_OLLAMA=1` on the proxy to reach Ollama by its container name
  (explained in the overlay and the configuration page); a nexus-engine follow-up should accept private names.
- Building from a git context needs Docker BuildKit (Docker Desktop, Docker Engine 23+). Podman's support for git
  build contexts has not been checked yet.
- The NEXUS Engine image is large (Node.js runtime plus the Rust binaries); only `nexus-proxy` runs.
- The other node languages are deprecated (ADR-034) and do not get this feature.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| `nexus_token_file must contain a 32-4096 character token without spaces` | Make the token longer (Nexus also needs 32+). |
| Log: `NEXUS Engine proxy not reachable or refused (http 401)` | The token in the node and the proxy differ. |
| Log: `... (http 404)` | The proxy runs without `--profile p2p-ai`. |
| Log: `... answered but is not a usable P2P-AI profile` | Another service or another profile version answers on `nexus_url`. |
| `model_engine nexus-runtime is reserved ...` | Use `auto` or `nexus-proxy` until the native backend exists (ADR-038 E4). The parity gate and pass list are built: [nexus-parity-gate.md](nexus-parity-gate.md). |

## 8. Test evidence

- Go node unit tests `nexus_backend_test.go` (handshake shapes, routing, fallback, forced mode, token never logged,
  config checks) and the full Go node and gateway suites; entrypoint tests `scripts/test_node_entrypoint.py`
  (`ModelEngine`). Cloud runs at commit 04ba90c, all pass:
  - [HistoryTest/runs/2026-12-01_070117Z_node-go_04ba90c](../../HistoryTest/runs/2026-12-01_070117Z_node-go_04ba90c/RUN.md) (Go node, 12 packages)
  - [HistoryTest/runs/2026-12-01_070209Z_gateway-go_04ba90c](../../HistoryTest/runs/2026-12-01_070209Z_gateway-go_04ba90c/RUN.md) (Go gateway, 6 packages)
  - [HistoryTest/runs/2026-12-01_070415Z_entrypoint_04ba90c](../../HistoryTest/runs/2026-12-01_070415Z_entrypoint_04ba90c/RUN.md) (entrypoint, 28 tests)
- E1b: `scripts/test_volunteer_roles.py` (`--nexus` overlay, token kept across `--force`, refusals), `docker compose
  config` of `compose.yml` + `compose.nexus.yml`, and `TestNexusLiveProxy` against a real `nexus-proxy` (nexus-engine
  6f1bf53, built natively, profile on, mock upstream): handshake, streamed generate and chat, embed. Cloud runs at
  commit 3946d1b, all pass:
  - [HistoryTest/runs/2026-12-01_071148Z_nexus-live_3946d1b](../../HistoryTest/runs/2026-12-01_071148Z_nexus-live_3946d1b/RUN.md) (real nexus-proxy)
  - [HistoryTest/runs/2026-12-01_071158Z_volunteer-setup_3946d1b](../../HistoryTest/runs/2026-12-01_071158Z_volunteer-setup_3946d1b/RUN.md) (setup.sh and options)
  - [HistoryTest/runs/2026-12-01_071237Z_desktop-core_3946d1b](../../HistoryTest/runs/2026-12-01_071237Z_desktop-core_3946d1b/RUN.md) (desktop core, options parsing)
- Not yet run: the volunteer stack with `--nexus` and a real model on the PC.
