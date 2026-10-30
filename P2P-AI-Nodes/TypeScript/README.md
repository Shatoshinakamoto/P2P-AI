# P2P-AI-Nodes — TypeScript Getting Started Guide

Welcome to the TypeScript implementation of P2P-AI-Nodes (Project A)! TypeScript is used for web-based components of the data plane that run in browser environments or Node.js.

## What Is Project A in TypeScript?

Project A TypeScript implements client-side components of the data plane — components that run in the browser or Node.js to interact with the P2P network. This is ideal for building web-based worker interfaces, client-side orchestration tools, and visualization tools.

## Folder Structure

```
P2P-AI-Nodes/TypeScript/
├── src/              # TypeScript source files
│   ├── worker.ts           # Worker daemon main loop
│   ├── pipeline_stage.ts   # Pipeline stage execution logic
│   ├── model_loader.py     # Model loading and management
│   ├── transport.py        # Worker-to-worker data channel
│   ├── planner.py          # Pipeline stage partitioning
│   └── utils.py            # Shared utilities
├── lib/                    # Library crates
├── tests/                  # Unit and integration tests
└── docs/                   # Documentation
    └── README.md           # This file
```

## Prerequisites

- Node.js 20 or later
- npm or yarn

## Install Dependencies

```bash
cd P2P-AI-Nodes/TypeScript
npm install
```

## Quick Start

```bash
# Build the TypeScript
npm run build

# Run the worker
npm start

# Run tests
npm test
```

## What Each Component Does

| Component | Purpose | Skill Level |
|-----------|---------|-------------|
| `worker.ts` | Worker daemon main loop | Beginner |
| `pipeline_stage.ts` | Pipeline stage execution | Intermediate |
| `model_loader.ts` | Model loading and management | Intermediate |
| `transport.ts` | Worker-to-worker data channel | Advanced |
| `planner.ts` | Pipeline stage partitioning | Advanced |

## Security Notes

- All cryptography uses Web Crypto API or Node.js crypto module — never roll your own crypto
- All input is validated before processing
- mTLS required for worker-to-worker communication

## How to Contribute

1. Read `README.md` to understand the architecture
2. Read `P2P-AI-Nodes/CPP/README.md` for the C++ reference implementation
3. Pick an item from `NEXT_TODO.md`
4. Make changes, test, and submit a pull request
