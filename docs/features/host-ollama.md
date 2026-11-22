# Host Ollama behind the ollama-guard proxy (AMD GPU on Windows and macOS)

Added 2026-11-10 at the maintainer's request (Pheonix). Opt-in; the bundled Ollama flow is unchanged.

## 1. Overview
Docker on Windows and macOS cannot pass an AMD GPU into a container, but the native Ollama installed on the host can use it. This mode
lets the node in Docker use that host Ollama. Because the host Ollama is unsandboxed, the node never talks to it directly: all calls go
through `ollama-guard` (`deploy/ollama_guard.py`), a small stdlib proxy that forwards only what a node needs.

## 2. How it works
```mermaid
flowchart LR
  N[p2p-node container] -->|backend, internal| G[ollama-guard container]
  G -->|host.docker.internal:11434| H[(Ollama on the host, GPU)]
```
Overlays: `deploy/compose.host-ollama.yml` (dev stack, use instead of `compose.ollama.yml`) and `deploy/peer-node/compose.host-ollama.yml`
(`setup.sh --host-ollama`, `setup.ps1 -HostOllama`). The bundled Ollama and the model-init job are switched off (profile `bundled`).

## 3. How it is secure
Threat: a compromised or buggy node, gateway job or model output tries to use the host Ollama to change the host (pull arbitrary models,
overwrite or delete models, create a model from a Modelfile with a hostile `FROM`/`ADAPTER`, set GPU/thread options, read files by
path), to exhaust it, or to reach other host ports.

| Control | Detail | Standard |
|---|---|---|
| Method + path allow-list | GET `/api/tags`, `/api/version`, `/api/ps`; POST `/api/chat`, `/api/generate`, `/api/embed`, `/api/embeddings`, `/api/show`. Everything else (pull, push, create, delete, copy, blobs, `/v1/*`) is 403 and never forwarded | CWE-441, NIST SC-7, AC-3 |
| Fixed upstream | One `http://host:port` checked at start-up; the path comes from the table, never from the client; no redirects | CWE-918 |
| Strict bodies | Content-Length required, size cap, JSON object, per-route key allow-list (`template`, `raw`, `modelfile`, `adapters`, `files`... are refused), model-name pattern and optional allow-list | CWE-20, ASVS V5 |
| Options | Sampling options only; `num_predict` and `num_ctx` capped (`-1` becomes the cap); GPU, thread, mmap, memory options are dropped | CWE-770 |
| Headers | Only `Content-Type` and `Accept` go upstream; client cookies, auth, forwarded-for are dropped; upstream status text and headers are not relayed | CWE-200 |
| Limits | Rate (token bucket), concurrency, response size, timeout | CWE-770, NIST SC-5 |
| Cloud models | `*-cloud` names are refused unless `P2P_HOST_OLLAMA_ALLOW_CLOUD=1` (prompts then leave the machine) | privacy |
| Host only | The upstream must be `host.docker.internal` unless `P2P_HOST_OLLAMA_HOST_ONLY=0` (`GUARD_HOST_ONLY`), so the guard reaches this host and never another machine on the LAN; it refuses to start otherwise (added 2026-11-12) | NIST SC-7, AC-4; CWE-918 |
| Container | Non-root, no capabilities, read-only root, memory and pid limits; the node stays on the internal network and only the guard joins `host_access` | CIS Docker 5.x |
| Logs | Method, path and byte counts only; never prompts, responses or client strings | CWE-117, CWE-532 |

## 4. How to use it
See [../tutorials/host-ollama-amd.md](../tutorials/host-ollama-amd.md). Settings (env of the guard): `GUARD_UPSTREAM` (from
`P2P_HOST_OLLAMA_URL`, default `http://host.docker.internal:11434`), `GUARD_HOST_ONLY` (from `P2P_HOST_OLLAMA_HOST_ONLY`, default `1`: only
`host.docker.internal` is accepted; `0` lets you name this PC's own LAN address on purpose), `GUARD_MODELS` (from `P2P_NODE_MODELS` in the peer node; `P2P_HOST_OLLAMA_MODELS`
in the dev stack), `GUARD_ALLOW_CLOUD`, `GUARD_MAX_BODY` (8 MiB), `GUARD_MAX_RESPONSE` (64 MiB), `GUARD_RATE` (20/s), `GUARD_BURST` (40),
`GUARD_MAX_CONCURRENT` (8 chat, generate and embed calls in flight, and since 2026-11-22 a separate pool of the same size for the status reads `GET /api/tags`, `/api/ps` and `/api/version`), `GUARD_MAX_NUM_PREDICT` (8192), `GUARD_MAX_NUM_CTX` (131072), `GUARD_TIMEOUT_S` (600).

The rate, burst and in-flight limits are shared by every node behind one guard. A refusal is logged as `ollama-guard: refused GET 429 (rate limit)` or `(too many requests in flight)`; the reason was added on 2026-11-21. That day the PC run with two Go nodes showed `/api/ps` bursts above 20 a second that used up the limits, so chat calls were refused too and the gateway answered `502`. The Go node now shares its status reads (NODE-SPEC section 4, "Heartbeats while busy"). The PC re-run on 2026-11-22 then showed 564 refusals, all "too many requests in flight": status reads and chats shared the 8 slots, and reads the Go nodes had stopped waiting for kept their slots. Status reads now have their own pool, and a Go node keeps at most one read of each path in flight. If you see these refusals, first check which kind of request is refused.

The rate, burst and in-flight limits are shared by every node behind one guard. A refusal is logged as `ollama-guard: refused GET 429 (rate limit)` or `(too many requests in flight)`; the reason was added on 2026-11-21. That day the PC run with two Go nodes showed `/api/ps` bursts above 20 a second that used up the limits, so chat calls were refused too and the gateway answered `502`. The Go node now shares its status reads (NODE-SPEC section 4, "Heartbeats while busy"). If you see these refusals, first check which kind of request is refused.

Operator placement (added 2026-11-15, [cpu-speedups.md](cpu-speedups.md)): `GUARD_NUM_GPU` (from `P2P_HOST_OLLAMA_NUM_GPU`, 0 to 999, empty = Ollama decides) and `GUARD_NUM_THREAD` (from `P2P_HOST_OLLAMA_NUM_THREAD`, 1 to 256, empty = Ollama decides) are written into every chat, generate and embed call. CPU eval rounds on the host set `P2P_HOST_OLLAMA_NUM_GPU=0` and `P2P_HOST_OLLAMA_NUM_THREAD=24` on the test PC. The node cannot send these options itself (the guard drops them), so only the operator chooses host resources; a malformed value stops the guard at start-up. Changing either value makes Ollama reload the model. Point `P2P_HOST_OLLAMA_URL` at a second Ollama (for example `http://host.docker.internal:11600`, started with `OLLAMA_HOST=127.0.0.1:11600`) to keep your everyday Ollama untouched.

Context per task (added 2026-11-15 for the volunteer hardware profile, `deploy/volunteer/setup.sh --hardware`): `GUARD_NUM_CTX` (from `P2P_HOST_OLLAMA_NUM_CTX`, 2048 to 262144, empty = off) is written as `num_ctx` into every chat and generate call and lowers the `num_ctx` cap to the same value, so every task gets the profile's context and Ollama does not reload the model for another size. Embedding calls keep their own context. A malformed value stops the guard at start-up.

## 5. Dependencies
Python 3.13 slim base (digest-pinned, same as the test image), standard library only. The host needs Ollama installed (any recent version).

## 6. Limitations and known risks
* **Your own models stay yours** (Go node, 2026-11-12). The host Ollama is shared with whatever you run yourself. The Go node now sees only the models in `P2P_NODE_MODELS`: it advertises only those to the gateway, `auto_load` loads your configured model even when you have another one loaded, and it never unloads your own models to stay under `max_loaded_models`. Before, every model you had loaded was advertised (a model list sent to the gateway, CWE-200). Since 2026-11-15 the Go node's `auto_load` loads every model in `P2P_NODE_MODELS` that is installed, up to 2, so the hardware profile's embedding model (`embeddinggemma`) is loaded and served next to the coding model; embedding-only models are loaded through `/api/embed`. The Python, TypeScript, Rust and C++ nodes still advertise every loaded model: with them, keep only the served model loaded on the host, or use the Go node (the default of the setup scripts).
* Several OSes (`-Preset dev-all`, `--sandbox` lists) work with the host Ollama since 2026-11-12 (`compose.host-ollama.os.<os>.yml`); all pairs share the one host Ollama.
* Other containers on the same Docker network can also reach `host.docker.internal` unless Docker is configured otherwise; only the node is pointed at the guard.
* The host Ollama sees every prompt (that is its job). Anything that can reach the guard can run inference on your GPU within the limits above.
* The GPU is a claim (`P2P_NODE_GPUS`); the node cannot see the host's hardware.
* Keep the host Ollama on loopback. Do not set `OLLAMA_HOST=0.0.0.0`: that exposes it to your network.
* An Ollama running on the host can still conflict with a bundled one on port 11434; use one or the other.

## 7. Troubleshooting
`ollama-guard` unhealthy: the host Ollama is not running or not reachable from Docker (see the tutorial). Model not found: pull it on the host.
403 in the node log: it asked for something the guard blocks (a pull, for instance); the node never needs to. Tests: `python -m unittest scripts/test_ollama_guard.py`.
