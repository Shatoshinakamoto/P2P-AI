# Latency Roadmap

Principle: simple wins first, deeper tuning later. Existing notes: [features/latency-optimization.md](features/latency-optimization.md). Every item needs a measured before/after; the stage 0 metrics and the baseline below are how to take those measurements.

| Stage | Item | Where |
|---|---|---|
| 0 (now) | Measure: time-to-first-token, tokens/s, per-hop latency, queue wait. Add metrics endpoint. Done in all four gateways 2026-11-09: six latency histograms on `GET /metrics`, with the same names in Go, Python, TypeScript and Rust, plus `ttft_ms` in the Go access log ([features/gateway-metrics.md](features/gateway-metrics.md)). Attached nodes forward Ollama's timings in their `completed` event since 2026-11-09 (NODE-SPEC 3.3, all five nodes), so the node-reported histograms fill for them too. The baseline tool `scripts/latency_baseline.py` (`docker-p2p --latency-baseline N`, [commands/latency-baseline.md](commands/latency-baseline.md)) sends fixed requests and reports count, mean, p50 and p95 of each histogram. First baseline taken 2026-11-09 on the maintainer's PC and targets set from it (below). | Gateways, Nodes |
| 1 | Stream tokens immediately (SSE/NDJSON); keep-alive connections; TCP_NODELAY and sized buffers (done in `tcp_channel.cpp`). | Gateways, Nodes |
| 1 | Prefer nearest/lowest-RTT cluster; skip tiers when the request is small (route straight to apex). | scheduler |
| 1 | Keep models warm (<= 2 per node); avoid reloads. | policy |
| 2 | Compress only when it saves time (adaptive: skip for small payloads, lz4 on fast links, zstd on slow). | compression |
| 2 | Overlap stages (micro-batching in pipeline), credit-based flow control tuning. | Nodes |
| 3 | Speculative decoding with a small tier-1 draft model verified by apex. | Nodes/Gateways |
| 3 | Predictive pre-warming, geo-aware clusters, KV-cache reuse per session. | scheduler |
| 4 | Tensor parallelism inside LAN-local groups. | Nodes |

## Stage 0 baseline (2026-11-09)

Taken with `python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <lang> --latency-baseline 20 --report pr96-<lang>.json` ([commands/latency-baseline.md](commands/latency-baseline.md)) for each node language on commit `6555189` (PR #96), one run per language, 05:31 to 06:02 UTC. Each run sent 20 streamed and 20 non-streamed requests, one at a time, with two fixed short prompts, `max_tokens` 32 and `temperature` 0, through the Docker P2P stack (gateway, one attached node, Ollama in the stack's own container).

Hardware: the maintainer's PC, Windows 11 (10.0.26300), Docker Desktop 29.9.2 on WSL2 (kernel 6.18.54), 20 CPUs and 47 GiB visible to the engine. Ollama ran on the CPU (Docker Desktop on Windows passes no AMD GPU through), so the generation speed is a CPU figure for a 1B model.

| Node | TTFT p50 / p95 (s, client) | Streamed total p50 / p95 (s) | Non-streamed total p50 / p95 (s) | Node first chunk mean (s) | Prompt eval mean (s) | Model load mean (ms) | Generation mean / p50 / p95 (tok/s) | Dispatch mean (ms) |
|---|---|---|---|---|---|---|---|---|
| Go | 0.750 / 0.829 | 1.187 / 1.891 | 1.031 / 2.031 | 0.727 | 0.052 | 0.76 | 21.5 / 35 / 48.5 | 0.11 |
| Python | 0.734 / 0.797 | 1.250 / 1.891 | 1.047 / 2.047 | 0.687 | 0.052 | 0.77 | 21.0 / 34.6 / 48.5 | 0.13 |
| TypeScript | 0.672 / 0.859 | 1.234 / 1.875 | 1.016 / 2.047 | 0.695 | 0.050 | 0.76 | 21.6 / 35 / 48.5 | 0.11 |
| Rust | 0.797 / 0.844 | 1.203 / 1.875 | 1.032 / 2.031 | 0.747 | 0.050 | 0.82 | 21.7 / 35 / 48.5 | 0.11 |
| C++ | 0.656 / 0.843 | 1.234 / 1.859 | 1.062 / 2.047 | 0.686 | 0.050 | 0.77 | 21.5 / 35 / 48.5 | 0.10 |

TTFT is the client's time to the first content chunk of a streamed request. The node first chunk, prompt eval, model load, generation and dispatch columns are the gateway's histograms ([features/gateway-metrics.md](features/gateway-metrics.md)) for exactly those 40 requests (20 for the two streamed-only families). All 40 requests succeeded on every node and all six histograms gained samples, which also shows that each node language forwards Ollama's timings (NODE-SPEC 3.3). The client-side figures are exact (nearest rank); the gateway p50 and p95 are bucket interpolations and as coarse as the buckets, so the means are the figures to compare between runs. The reports (`pr96-<lang>.json`, report fact `latency_baseline`) are kept with the project's test records.

What the numbers say:
* The five node languages are within noise of each other. The node language is not where the latency comes from.
* The gateway's own work is negligible: dispatch takes about 0.1 ms per request.
* Time to first token is almost entirely the node's first chunk (mean 0.69 to 0.75 s). Of that, prompt evaluation is about 0.05 s and the model load under 1 ms (the model stayed warm). The remaining 0.6 s or so is the wait for the node's next poll plus transport: the node images poll every second (`P2P_NODE_HEARTBEAT_S`, default 1 in `deploy/node-native-entrypoint.sh`; a node's own default `heartbeat_interval_s` is 5 s, which would make this wait about 2.5 s), so a job waits half a second on average before the node sees it. Cutting that wait is the stage 1 item with the largest effect.
* The generation-speed mean (about 21.5 tok/s) is below its p50 (35 tok/s), so about half of the 40 samples per node fall under 20 tok/s. Whether streamed and non-streamed requests report different speeds, or count tokens differently, is to be checked in stage 1 before this figure is used for anything but regression tracking.
* A 32-token answer takes 1.0 to 1.25 s at p50 and about 1.9 to 2.05 s at p95. The p95 adds roughly one more generation's worth, so the tail is generation time, not the gateway.

## Targets (set 2026-11-09 from the baseline)

Regression bounds for this hardware class (a 1B model on the CPU, one attached node, single-cluster path). A later run of the same command must stay inside them; a run outside them points at the change that caused it.

| Figure | Bound |
|---|---|
| Client time to first token (streamed) | p50 ≤ 1.0 s, p95 ≤ 1.5 s |
| Streamed total, 32 tokens | p50 ≤ 1.5 s, p95 ≤ 2.5 s |
| Non-streamed total, 32 tokens | p50 ≤ 1.5 s, p95 ≤ 2.5 s |
| Gateway dispatch | mean ≤ 1 ms, p95 ≤ 5 ms |
| Node prompt evaluation (the two fixed prompts) | mean ≤ 0.1 s |
| Failed requests | 0 |

Improvement targets for stage 1, same hardware and command:
* Client time to first token p50 ≤ 0.3 s and p95 ≤ 0.5 s, by taking the poll wait out of the attached-node path: hold the heartbeat open at the gateway until a command arrives or a short timeout passes (a long poll, within `GATEWAY_HEARTBEAT_TIMEOUT_SEC`), so a command reaches the node at once and without more traffic. That wait is most of today's 0.7 s, and `P2P_NODE_HEARTBEAT_S` cannot go below 1 s.
* Node first chunk mean ≤ 0.15 s: the same item, measured at the gateway.
* **Status (2026-11-12):** the long poll is built in the Go gateway and the Go node (NODE-SPEC section 3, "Instant
  pickup"; `wait_ms` and `held`). The other four nodes and gateways keep polling and still work with it. The cloud
  comparison runs ([commands/volunteer-compare.md](commands/volunteer-compare.md)) measure it with the mock model; this
  baseline is to be taken again on the PC with a real model.
* Generation speed is bound by the hardware and gets no target. It is tracked for regressions once the streamed and non-streamed figures above are understood.

A later baseline is taken with the same command and compared by the means. A run with another model or on other hardware is a baseline of its own, not a comparison. The suggested target from before the baseline (p50 first token under 1.5 s) is met already and is replaced by the bounds above.
