# Latency Roadmap

Principle: simple wins first, deeper tuning later. Existing notes: [features/latency-optimization.md](features/latency-optimization.md). No benchmarks exist yet, so every item needs a measured before/after. The stage 0 metrics are how to take those measurements.

| Stage | Item | Where |
|---|---|---|
| 0 (now) | Measure: time-to-first-token, tokens/s, per-hop latency, queue wait. Add metrics endpoint. Done in all four gateways 2026-11-09: six latency histograms on `GET /metrics`, with the same names in Go, Python, TypeScript and Rust, plus `ttft_ms` in the Go access log ([features/gateway-metrics.md](features/gateway-metrics.md)). Attached nodes forward Ollama's timings in their `completed` event since 2026-11-09 (NODE-SPEC 3.3, all five nodes), so the node-reported histograms fill for them too. The baseline tool `scripts/latency_baseline.py` (`docker-p2p --latency-baseline N`, [commands/latency-baseline.md](commands/latency-baseline.md)) sends fixed requests and reports count, mean, p50 and p95 of each histogram. Next: the first baseline run on real hardware, then the targets. | Gateways, Nodes |
| 1 | Stream tokens immediately (SSE/NDJSON); keep-alive connections; TCP_NODELAY and sized buffers (done in `tcp_channel.cpp`). | Gateways, Nodes |
| 1 | Prefer nearest/lowest-RTT cluster; skip tiers when the request is small (route straight to apex). | scheduler |
| 1 | Keep models warm (<= 2 per node); avoid reloads. | policy |
| 2 | Compress only when it saves time (adaptive: skip for small payloads, lz4 on fast links, zstd on slow). | compression |
| 2 | Overlap stages (micro-batching in pipeline), credit-based flow control tuning. | Nodes |
| 3 | Speculative decoding with a small tier-1 draft model verified by apex. | Nodes/Gateways |
| 3 | Predictive pre-warming, geo-aware clusters, KV-cache reuse per session. | scheduler |
| 4 | Tensor parallelism inside LAN-local groups. | Nodes |

Targets are to be set after stage 0 (suggest p50 first token < 1.5 s on a single-cluster path). Take the baseline with `python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <lang> --latency-baseline 20 --report baseline-<lang>.json` for each node language and record the hardware with it. Known before measuring: an attached node picks up a job on its next poll, so its time to first token includes up to `heartbeat_interval_s` (default 5 s) of waiting.
