# Latency Optimization — Simple Improvements

## Overview

Latency is a key focus for the P2P Network GPU. The current design prioritizes
simple, measurable latency improvements with plans for more advanced optimizations
later.

## Current Latency Budget

| Component | Estimated Latency | Notes |
|-----------|------------------|-------|
| Client → Gateway HTTP | 5-20 ms | Depends on network |
| Gateway validation + routing | 2-5 ms | Model lookup, cluster selection |
| Tier 1 processing | 10 ms + inference | Input shard processing |
| Tier 1 → Tier 2 transfer | 5 ms | Compressed transfer |
| Tier 2 aggregation | 25 ms + inference | Cross-shard merging |
| Tier 2 → Tier 3 transfer | 5 ms | Compressed transfer |
| Tier 3 prep | 50 ms + inference | Context consolidation |
| Tier 3 → Apex transfer | 5 ms | Compressed transfer |
| Apex synthesis | 100 ms + inference | Final thorough response |
| Apex → Client response | 5-20 ms | Depends on network |
| **Total (excl. inference)** | **~152-192 ms** | 4-tier ladder |

## Simple Latency Improvements (Implemented)

### 1. Credit-Based Flow Control

The TCP data channel uses credit-based flow control (CWE-400):
- Sender cannot overwhelm receiver
- Bounded in-flight data per channel
- Prevents head-of-line blocking

### 2. Compression for Bandwidth-Constrained Links

Compression reduces transfer time on slower connections:
- zstd-json-binary: 3.85x ratio for general traffic
- lz4-msgpack: 2.95x ratio, ultra-low latency
- Only compresses payloads above `min_compress_bytes` (default 1 KB)

### 3. Cluster-Aware Scheduling

The cluster scheduler places stages to minimize latency:
- Prefers higher-throughput clusters
- Considers inter-cluster latency
- Apex cluster used only when needed (≥64 GB VRAM threshold)

### 4. TCP_NODELAY and Tuned Socket Buffers

`PlainTcpTransport` sets:
- `TCP_NODELAY` — disables Nagle's algorithm for low-latency small packets
- `SO_SNDBUF` / `SO_RCVBUF` — 1 MiB OS socket buffers
- Non-blocking connect with timeout

## Latency Measurement (Future)

Planned latency tracking:
- Per-stage timing (start/end timestamps)
- Inter-cluster transfer time
- Compression/decompression time
- End-to-end time-to-first-token (TTFT)
- End-to-end time-to-complete (TTC)

## Future Latency Optimizations

| Optimization | Description | Priority |
|-------------|-------------|----------|
| RDMA / GPU-direct | Zero-copy GPU-to-GPU transfer | High |
| QUIC transport | Reduced connection setup latency | High |
| Adaptive compression | Choose algorithm based on RTT | Medium |
| Predictive scheduling | Pre-warm clusters based on history | Medium |
| Edge clustering | Geo-aware cluster selection | Low |
| Connection pooling | Reuse inter-cluster connections | Medium |

## How to Measure

When running the gateway and workers:

```bash
# Enable timing headers (future)
curl -i -X POST http://localhost:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{"model":"llama3.1:8b","messages":[{"role":"user","content":"Hi"}],"stream":false}'

# Look for: X-Processing-Time, X-Cluster-Hops, X-Compression-Ratio
```

## Trade-offs

| Factor | Impact | Mitigation |
|--------|--------|------------|
| More tiers | Higher latency, better quality | Configurable max tiers |
| Compression | CPU overhead, lower transfer time | Only compress >1 KB payloads |
| Apex cluster | Higher latency, higher quality | Optional, configurable threshold |
| CPU fallback | Higher latency for CPU models | Configurable enable/disable |
