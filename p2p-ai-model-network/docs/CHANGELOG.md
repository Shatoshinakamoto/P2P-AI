# Changelog
## [Unreleased]
### Added
- Web platform rewrite (chat, projects, admin console, usage caps, OpenAI/Ollama APIs, Playwright+vitest tests); see WEB_PLATFORM.md (2026-10-30).
- Ollama-compatible API facade (`gateway/internal/ollama`): request/response types,
  `Adapter`/`MultiAdapter` interface, `LocalOllama` HTTP adapter, `/api/chat` and
  `/api/generate` handlers with SSE streaming, `/api/tags` listing, request size
  limits, safe error mapping, unit tests.
- Docs: `docs/features/ollama-integration.md` (architecture, security, usage).
- Cluster scheduler (`gateway/internal/cluster/scheduler`): 3-way cluster tiers
  (standard/aggregator/apex-prep) plus optional 4th apex cluster (≥64-96 GB VRAM)
  for final synthesis. Stage distribution across tiers with capacity validation,
  health-aware selection, latency estimation.
- Compression config (`gateway/internal/compression/config`): zstd-json-binary,
  toon-compact, lz4-msgpack wire formats with configurable thresholds, decompression
  bomb protection, savings calculation.

## [0.1.0] - 2026-10-28
### Added
- Web platform rewrite (chat, projects, admin console, usage caps, OpenAI/Ollama APIs, Playwright+vitest tests); see WEB_PLATFORM.md (2026-10-30).
- control.proto draft; Go scheduler with model affinity, loaded-model cap and eviction; Go worker policy gate;
  subsystem placeholders (adapters, web, cli, sdk); docs. Go/proto sources are UNVERIFIED (no toolchain in sandbox).
