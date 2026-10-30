#!/usr/bin/env python3
"""
P2P-AI-Nodes — Python Worker Daemon

A Python implementation of the P2P-AI-Nodes worker daemon that contributes
GPU/CPU resources to the distributed inference network.

## Overview

The P2P-AI-Nodes Python worker is the compute layer that runs on physical machines to execute AI model inference. Workers report their capabilities to the gateway, receive assigned pipeline stages, execute them on local GPU/CPU hardware, and transfer activations directly to the next worker.

## Features

- Peer enrollment and authentication with the gateway
- Capability reporting to the gateway
- Model loading and management on workers
- Pipeline stage execution
- Worker-to-worker activation transfer (mTLS)
- Status reporting and heartbeats to the gateway

## Folder Structure

```
P2P-AI-Nodes/Python/
├── src/              # Python source files
│   ├── worker.py           # Worker daemon main loop
│   ├── pipeline_stage.py   # Pipeline stage execution logic
│   ├── model_loader.py     # Model loading and management
│   ├── transport.py        # Worker-to-worker data channel (mTLS)
│   ├── planner.py          # Pipeline stage partitioning
│   └── utils.py            # Shared utilities
├── gui/                    # GUI implementation
│   └── worker_gui.py       # Worker GUI application
├── tests/                  # Unit and integration tests
│   ├── test_worker.py
│   ├── test_pipeline.py
│   └── test_transport.py
├── docs/                   # Documentation
│   └── README.md           # This file
├── requirements.txt
└── .env.example
```

## Prerequisites

- Python 3.10 or later
- pip (Python package manager)

## Install Dependencies

```bash
cd P2P-AI-Nodes/Python
pip install -r requirements.txt
```

## Quick Start

```bash
# Run the worker daemon
python src/worker.py --node-name my-gpu-node --gateway http://localhost:8080 --tls-pin SHA256:xx:xx:xx --compute-mode gpu --vram-gb 24

# Run the GUI (optional GUI version)
python src/gui/worker_gui.py

# Run tests
python -m pytest tests/
```

## What Each Component Does

| Component | Purpose | Skill Level |
|-----------|---------|-------------|
| `worker.py` | Worker daemon main loop, registration, heartbeat | Beginner |
| `pipeline_stage.py` | Pipeline stage execution, tensor operations | Intermediate |
| `model_loader.py` | Model loading (GGUF, ONNX, GGML) | Intermediate |
| `transport.py` | Worker-to-worker data channel (mTLS) | Advanced |
| `planner.py` | Pipeline stage partitioning logic | Advanced |
| `gui/worker_gui.py` | Worker GUI application | Beginner |

## Security Notes

- All cryptography uses Python's `cryptography` library — never roll your own crypto
- All input is validated before processing
- mTLS required for worker-to-worker communication

## How to Contribute

1. Read `README.md` to understand the architecture
2. Read `P2P-AI-Nodes/CPP/README.md` for the C++ reference implementation
3. Pick an item from `NEXT_TODO.md`
4. Make changes, test, and submit a pull request
