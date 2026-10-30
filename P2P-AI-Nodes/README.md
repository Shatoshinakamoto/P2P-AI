# P2P-AI-Nodes

Distributed AI inference network — C++20 data plane / runtime.

## Overview

P2P-AI-Nodes is the **data plane** of the P2P Network GPU project. It executes one AI model partitioned across multiple physical GPUs using pipeline parallelism. Workers provide GPU/CPU resources, and the gateway (Project B) coordinates scheduling.

## Project Structure

```
P2P-AI-Nodes/
├── CPP/              # C++20 implementation (primary)
│   ├── src/
│   │   ├── gguf.cpp              # GGUF v3 model file parser
│   │   ├── llama_adapter.cpp     # llama.cpp/GGML backend adapter
│   │   ├── tcp_channel.cpp       # TCP data channel with credit flow control
│   │   ├── cluster_planner.cpp   # 3-way cluster + apex cluster planning
│   │   ├── prompt_verifier.cpp   # Prompt vs response drift verification
│   │   ├── compression.cpp       # zstd/lz4/no-compression with bomb protection
│   │   ├── ed25519_verifier.cpp  # libsodium-backed Ed25519 signature verification
│   │   ├── mtls_transport.cpp    # OpenSSL TLS 1.3 mTLS mutual authentication
│   │   └── test_runtime.cpp      # 100+ unit + security tests
│   ├── include/p2pgpu/
│   │   ├── gguf.hpp                  # GGUF parser declarations
│   │   ├── llama_adapter.hpp         # llama adapter declarations
│   │   ├── tcp_channel.hpp           # TCP channel declarations
│   │   ├── cluster_planner.hpp       # 3-way cluster + apex cluster planning
│   │   ├── prompt_verifier.hpp       # prompt vs response verification
│   │   ├── compression.hpp           # compression layer declarations
│   │   ├── ed25519_verifier.hpp      # Ed25519 signature verifier declarations
│   │   └── mtls_transport.hpp        # mTLS transport declarations
│   └── docs/                   # Documentation
│       ├── THREAT-MODEL.md     # Threat model documentation
│   │   └── features/
│   └── README.md           # This file — Getting started guide
├── Go/              # Go language folder (planned)
│   ├── src/
│   │   └── ...
│   └── README.md
├── Rust/            # Rust language folder (planned)
│   ├── src/
│   │   └── ..
│   └── README.md
└── Python/          # Python language folder (new)
    ├── src/
    │   └── worker.py          # Worker daemon main loop
│   ├── gui/
│   │   └── worker_gui.py       # Worker GUI application
│   ├── tests/
│   │   └── README.md
│   ├── docs/
│   │   └── README.md
│   └── requirements.txt
│   └── .env.example
│   └── README.md           # Python getting started guide
```

## Quick Start

### C++ Build & Test

```bash
cd P2P-AI-Nodes/CPP
make test smoke
```

### Python Worker

```bash
cd P2P-AI-Nodes/Python
pip install -r src/requirements.txt
python src/worker.py --node-name my-gpu-node --gateway http://localhost:8080 --tls-pin SHA256:xx:xx:xx --compute-mode gpu --vram-gb 24
```

### Python Worker GUI

```bash
cd P2P-AI-Nodes/Python/gui
python worker_gui.py
```

## Components Overview

| Component | Purpose | Language |
|-----------|---------|----------|
| `execution_plan.hpp` | Signed execution plan + worker authorization | C++ |
| `framing.hpp` | 32-byte frame header, CRC32, sequence replay guard | C++ |
| `compute_backend.hpp` | Backend abstraction + CPU reference | C++ |
| `pipeline_planner.hpp` | Capacity- & latency-aware layer partitioning | C++ |
| `stage_runner.hpp` | Pipeline stage: frame → validate → forward → frame | C++ |
| `worker.py` | Worker daemon main loop, registration, heartbeat | Python |
| `pipeline_stage.py` | Pipeline stage execution logic | Python |
| `model_loader.py` | Model loading (GGUF, ONNX, GGML) | Python |
| `transport.py` | Worker-to-worker data channel (mTLS) | Python |
| `planner.py` | Pipeline stage partitioning logic | Python |
| `worker_gui.py` | Worker GUI application | Python |

## Security Principles

- **Model identity**: SHA-256 digest, not human-readable names
- **No arbitrary remote execution**: Typed operations only
- **Worker-side policy**: Workers independently enforce authorization
- **mTLS**: Authenticated encrypted worker-to-gateway communication
- **Replay protection**: Sequence numbers, nonces, expiry, bounded replay cache

## Documentation

- `docs/PROJECT_MEMORY.md` — Durable facts and status
- `docs/DECISIONS.md` — ADR-001 through ADR-014
- `docs/ROADMAP.md` — M0 through M8 milestones
- `docs/TODO.md` — Implementation progress
- `docs/CHANGELOG.md` — Version history
- `docs/SECURITY-LOG.md` # Threat model documentation
- `docs/SECURITY-LOG.md` | Threat model documentation |

## Quick Start

### C++ Build & Test

```bash
cd P2P-AI-Nodes/CPP
make test smoke
```

### Python Worker

```bash
cd P2P-AI-Nodes/Python/src
pip install -r requirements.txt
python worker.py --node-name my-gpu-node --gateway http://localhost:8080 --tls-pin SHA256:xx:xx:xx --compute-mode gpu --vram-gb 24
```

### Python Worker GUI

```bash
cd P2P-AI-Nodes/Python/gui
python worker_gui.py
```

## Contributing

See `CONTRIBUTING.md` for contribution guidelines.

## License

Open source. See project LICENSE file.
