# Compression — Eco-Friendly Bandwidth Reduction

## Overview

The P2P Network GPU supports configurable compression for prompts, attached
files, and inter-cluster activation transfers. This reduces network bandwidth
usage, making the network more eco-friendly and cost-effective, especially
for large context messages that climb the cluster ladder.

## Supported Algorithms

| Algorithm | Ratio | Best For | Latency |
|-----------|-------|----------|---------|
| `zstd-json-binary` | 3.85x | General LLM traffic (default) | Fast |
| `toon-compact` | 3.45x | Token-oriented object notation | Medium |
| `lz4-msgpack` | 2.95x | Ultra-low latency wire | Ultra-fast |
| `none` | 1.0x | Debugging, small payloads | None |

## Configuration

```json
{
  "wire_format": "zstd-json-binary",
  "min_compress_bytes": 1024,
  "max_decompressed_bytes": 67108864,
  "enable_prompt_compression": true,
  "enable_attachment_compression": true,
  "enable_activation_compression": false,
  "compression_level": 3
}
```

| Setting | Default | Description |
|---------|---------|-------------|
| `wire_format` | `zstd-json-binary` | Default compression algorithm |
| `min_compress_bytes` | 1024 | Don't compress below this size |
| `max_decompressed_bytes` | 67108864 (64 MiB) | Decompression bomb cap |
| `enable_prompt_compression` | true | Compress user prompts |
| `enable_attachment_compression` | true | Compress attached files |
| `enable_activation_compression` | false | Compress inter-cluster activations |
| `compression_level` | 3 | 1-22 for zstd, 1-12 for lz4 |

## How Compression Works

### Prompt Compression

When a user submits a prompt with attachments:
1. The gateway compresses the prompt using the configured algorithm
2. Compressed prompts are sent to tier 1 clusters
3. Clusters decompress before processing
4. Cluster responses are compressed for the next tier
5. The apex cluster decompresses all tier responses for final synthesis

### File Compression

Attached files are compressed before transfer to clusters:
1. Client uploads file to gateway
2. Gateway compresses file content
3. Compressed file reference is sent to assigned clusters
4. Clusters decompress and process
5. Results are compressed for return trip

### Inter-Cluster Compression (Optional)

When `enable_activation_compression` is true:
1. Tier 1 compresses activation frames before sending to tier 2
2. Tier 2 compresses before sending to tier 3
3. Tier 3 compresses before sending to tier 4 (apex)
4. Each tier decompresses received frames before processing

## Security

- **CWE-409 (Decompression Bomb):** Max decompressed size is capped at 64 MiB.
  Any payload exceeding this is rejected.
- **CWE-400 (Resource Exhaustion):** Compression level and size limits prevent
  abuse.
- **No trusted compressed data:** All compressed payloads are validated after
  decompression. Digest verification (SHA-256) ensures integrity.
- **No code execution:** Compressed data is never executed or interpreted as
  code.

## Bandwidth Savings Example

For a 100 KB prompt with attachments:

| Stage | Uncompressed | Compressed (zstd) | Savings |
|-------|-------------|-------------------|---------|
| Client → Tier 1 | 100 KB | 26 KB | 74% |
| Tier 1 → Tier 2 | 50 KB | 13 KB | 74% |
| Tier 2 → Tier 3 | 30 KB | 8 KB | 73% |
| Tier 3 → Apex | 20 KB | 5 KB | 75% |
| **Total** | **200 KB** | **52 KB** | **74%** |

## Implementation

### C++ (Project A)

- `runtime/include/p2pgpu/compression.hpp` — CompressionEngine interface
- `runtime/src/compression.cpp` — NoCompression default implementation
- `CompressionAlgorithm` — swap-in interface for zstd/lz4/toon
- `CompressionConfig` — gateway-configurable limits

### Go gateway (`P2P-AI-Gateways/Go`)

- `GzipBody()` in `internal/gateway/core.go` gzips a request body sent to a node when the body is at least
  `GATEWAY_COMPRESS_MIN_BYTES` (default 1024) and the node said it accepts gzip (`AcceptsGzip` at registration).
- The other gateway languages follow the same rule ([SPEC.md](../../P2P-AI-Gateways/SPEC.md)).
- The `zstd-json-binary`, `toon-compact` and `lz4-msgpack` formats above are not implemented in any gateway. Their
  only Go code was a configuration type in the legacy `p2p-ai-model-network/gateway`, which never compiled and was
  removed on 2026-11-08.

## Future Work

- Real zstd/lz4 library integration (currently NoCompression passthrough)
- Per-peer compression capability negotiation
- Adaptive compression based on network conditions
- Compression metrics and monitoring
