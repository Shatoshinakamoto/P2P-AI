# P2P-AI-Gateways — TypeScript Getting Started Guide

Welcome to the TypeScript implementation of P2P-AI-Gateways (Project B)! TypeScript is used for the frontend-facing gateway API and client-side logic.

## What Is Project B in TypeScript?

Project B TypeScript implements the **control plane** — it makes decisions about scheduling, authentication, and job distribution. Workers connect to the gateway to receive work, and clients connect to the gateway to send inference requests.

## Folder Structure

```
P2P-AI-Gateways/TypeScript/
├── src/              # TypeScript source files
│   ├── gateway.ts          # Gateway server main loop
│   ├── scheduler.py        # Capability-based placement scheduler
│   ├── cluster.py          # 3-way cluster + apex cluster routing
│   ├── compression.py      # Compression configuration
│   └── ollama.py           # Ollama-compatible API facade
├── lib/                    # Library code
├── components/             # React components
├── tests/                  # Unit and integration tests
└── docs/                   # Documentation
    └── README.md           # This file
```

## Prerequisites

- Node.js 20 or later
- npm or yarn

## Install Dependencies

```bash
cd P2P-AI-Gateways/TypeScript
npm install
```

## Quick Start

```bash
# Build the TypeScript
npm run build

# Run the gateway server
npm start

# Run tests
npm test
```

## What Each Component Does

| Component | Purpose | Skill Level |
|-----------|---------|-------------|
| `gateway.ts` | Gateway server main loop | Beginner |
| `scheduler.ts` | Capability-based placement scheduler | Intermediate |
| `cluster.ts` | 3-way cluster + apex cluster routing | Intermediate |
| `compression.ts` | Compression configuration (zstd/lz4/toon) | Intermediate |
| `ollama.ts` | Ollama-compatible API facade | Advanced |

## What to Implement

The TypeScript gateway needs:

1. **Worker enrollment**: Authenticate and enroll worker peers
2. **Capability reporting**: Accept worker capability reports
3. **Signed plans**: Issue signed execution plans to workers
4. **Session management**: Track active inference sessions
5. **Ollama API**: Expose Ollama-compatible HTTP endpoints
6. **Cluster management**: Group workers into clusters by hardware

## Security Notes

- All cryptography uses Web Crypto API or Node.js crypto module — never roll your own crypto
- Never hard-code keys or secrets
- All input is validated before processing

## How to Contribute

1. Read `README.md` to understand the architecture
2. Read `P2P-AI-Gateways/Go/README.md` for the Go reference implementation
3. Pick an item from `NEXT_TODO.md`
4. Make changes, test, and submit a pull request
