# Glossary (for non-experts)

| Term | Plain-English meaning |
|---|---|
| **Model / LLM** | The AI "brain" that writes answers. A very large file of numbers. |
| **Inference** | Using a model to produce an answer. |
| **GPU / VRAM** | Graphics card and its memory. Big models need lots of VRAM. |
| **Node / peer / worker** | A computer donating GPU or CPU power (software: P2P-AI-Nodes). |
| **Gateway** | The gatekeeper every request passes through (software: P2P-AI-Gateways). |
| **Cluster / tier** | A group of similar-strength nodes; tiers: standard, aggregator, apex-prep, apex (>= 64 GB VRAM). |
| **Pipeline parallelism** | Splitting one model by layers across machines. |
| **Control plane / data plane** | Small coordination messages via the gateway vs. heavy tensors sent node-to-node (gateway never relays them, ADR-001). |
| **Ollama-compatible API** | The `/api/chat`, `/api/generate`, `/api/tags` style of Ollama. |
| **Token** | Word-piece; the unit for usage metering and caps. |
| **mTLS / TLS pin** | Both sides prove identity with certificates / node remembers the gateway certificate fingerprint. |
| **Ed25519** | Signature scheme used to sign execution plans. |
| **Digest (SHA-256)** | File fingerprint; models are identified by digest, not name. |
| **zstd / lz4** | Compression algorithms (smaller vs. faster). |
| **ADR** | Architecture Decision Record. |
