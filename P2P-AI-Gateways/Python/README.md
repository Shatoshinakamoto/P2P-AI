# P2P-AI-Gateways — Python Getting Started Guide

Welcome to the Python implementation of P2P-AI-Gateways (Project B)! Python is used for the gateway control plane — the coordinator that decides which workers run which jobs.

## What Is Project B in Python?

Project B Python implements the **control plane** — it makes decisions about scheduling, authentication, and job distribution. Workers connect to the gateway to receive work, and clients connect to the gateway to send inference requests.

## Folder Structure

```
P2P-AI-Gateways/Python/
├── src/              # Python source files
│   ├── gateway.py          # Gateway server main loop
│   ├── scheduler.py        # Capability-based placement scheduler
│   ├── cluster.py          # 3-way cluster + apex cluster routing
│   ├── compression.py      # Compression configuration
│   └── ollama.py           # Ollama-compatible API facade
├── gui/                    # GUI implementation
│   └── admin_dashboard.py  # Admin dashboard GUI
├── tests/                  # Unit and integration tests
│   ├── test_scheduler.py
│   └── test_gateway.py
└── docs/                   # Documentation
    └── README.md           # This file
```

## Prerequisites

- Python 3.10 or later
- pip (Python package manager)

## Install Dependencies

```bash
cd P2P-AI-Gateways/Python
pip install -r requirements.txt
```

## Quick Start

```bash
# Run the gateway server
python src/gateway.py --listen 0.0.0.0:8080 --ollama-url http://localhost:11434

# Run the GUI
python src/gui/admin_dashboard.py

# Run tests
python -m pytest tests/
```

## What Each Component Does

| Component | Purpose | Skill Level |
|-----------|---------|-------------|
| `gateway.py` | Gateway server main loop, HTTP API | Beginner |
| `scheduler.py` | Capability-based placement scheduler | Intermediate |
| `cluster.py` | 3-way cluster + apex cluster routing | Intermediate |
| `compression.py` | Compression configuration (zstd/lz4/toon) | Intermediate |
| `ollama.py` | Ollama-compatible API facade | Advanced |
| `gui/admin_dashboard.py` | Admin dashboard GUI | Advanced |

## What to Implement

The Python gateway needs:

1. **Worker enrollment**: Authenticate and enroll worker peers
2. **Capability reporting**: Accept worker capability reports
3. **Signed plans**: Issue signed execution plans to workers
4. **Session management**: Track active inference sessions
5. **Ollama API**: Expose Ollama-compatible HTTP endpoints
6. **Cluster management**: Group workers into clusters by hardware

## Security Notes

- All cryptography uses Python's `cryptography` library — never roll your own crypto
- Never hard-code keys or secrets
- All input is validated before processing

## How to Contribute

1. Read `README.md` to understand the architecture
2. Read `P2P-AI-Gateways/Go/README.md` for the Go reference implementation
3. Pick an item from `NEXT_TODO.md`
4. Make changes, test, and submit a pull request
