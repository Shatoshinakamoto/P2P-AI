# P2P-AI-Nodes — C++ Getting Started Guide

Welcome to the C++ implementation of P2P-AI-Nodes (Project A)! This is the worker runtime that runs on physical machines to supply GPU/CPU power to the P2P network.

## What Is Project A?

Project A is the **data plane** — it handles the actual computation. When a gateway assigns work to a worker, this C++ code runs on the worker's machine to execute AI model inference on the GPU or CPU.

Think of it like the engine of a car — it's the part that actually does the work.

## Folder Structure

```
P2P-AI-Nodes/CPP/
├── src/              # Source code files (.cpp)
│   ├── smoke_main.cpp        # Demo: runs a 2-stage pipeline in memory
│   ├── gguf.cpp              # GGUF model file parser
│   ├── llama_adapter.cpp     # llama.cpp/GGML backend adapter
│   ├── tcp_channel.cpp       # TCP data channel for worker-to-worker transfer
│   ├── cluster_planner.cpp   # 3-way cluster + apex cluster planning
│   ├── prompt_verifier.cpp   # Prompt vs response drift verification
│   ├── compression.cpp       # zstd/lz4 compression layer
│   ├── ed25519_verifier.cpp  # Ed25519 signature verification
│   └── mtls_transport.cpp    # OpenSSL TLS 1.3 mTLS transport
├── include/p2pgpu/*.hpp      # Header files (declarations)
├── tests/test_runtime.cpp    # 100+ unit and security tests
├── docs/                     # Documentation
└── protocol/                 # Protocol specifications
```

## Prerequisites

- g++ 12 or later
- make
- Optional: libsodium (for Ed25519 signatures), OpenSSL (for mTLS), libzstd (compression), liblz4 (compression)

## Build Instructions

```bash
cd P2P-AI-Nodes/CPP

# Basic build (no crypto/compression libraries)
make test smoke

# Production build (with all security features)
# First, edit the Makefile to uncomment:
# CXXFLAGS += -DHAVE_SODIUM -DHAVE_OPENSSL -DHAVE_ZSTD -DHAVE_LZ4
# LDFLAGS  += -lsodium -lssl -lcrypto -lzstd -llz4
make test smoke
```

### Install Dependencies (Ubuntu/Debian)

```bash
sudo apt-get update
sudo apt-get install -y g++ make libssl-dev libsodium-dev libzstd-dev liblz4-dev
```

## What Each File Does

| File | Purpose | Skill Level |
|------|---------|-------------|
| `smoke_main.cpp` | Demo: runs a 2-stage pipeline in memory to verify the pipeline works | Beginner |
| `gguf.cpp` | Parses GGUF model files (the format llama.cpp uses) | Intermediate |
| `llama_adapter.cpp` | Connects GGUF models to the ComputeBackend interface | Intermediate |
| `tcp_channel.cpp` | Sends activation frames between workers over TCP | Intermediate |
| `cluster_planner.cpp` | Decides which worker cluster gets which model layers | Intermediate |
| `prompt_verifier.cpp` | Checks if worker responses match the original prompt | Intermediate |
| `compression.cpp` | Compresses/decompresses data to save bandwidth | Intermediate |
| `ed25519_verifier.cpp` | Verifies Ed25519 signatures on execution plans | Advanced |
| `mtls_transport.cpp` | mTLS transport for encrypted worker-to-worker communication | Advanced |

## How to Contribute

1. **Read the protocol**: Read `docs/protocol-v0.1.md` to understand the wire format
2. **Read the headers**: All `.hpp` files have detailed comments explaining what each function does
3. **Run the tests**: `make test` runs 100+ checks including negative/security tests
4. **Pick an issue**: Look at `docs/TODO.md` for items marked `[ ]` (not started)
5. **Submit a PR**: Fork, make changes, test, and submit a pull request

## Security Notes

- All cryptography uses vetted libraries (libsodium, OpenSSL) — never roll your own crypto
- `PlainTcpTransport` is DEV ONLY — never use on untrusted networks
- `DenyAllVerifier` rejects all plans until real crypto is wired
- All input is bounds-checked to prevent buffer overflows
