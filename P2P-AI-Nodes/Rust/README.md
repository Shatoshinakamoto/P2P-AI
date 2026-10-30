# P2P-AI-Nodes — Rust Getting Started Guide

Welcome to the Rust implementation of P2P-AI-Nodes (Project A)! Rust is used for memory-safe components where memory safety is critical.

## What Is Project A in Rust?

Rust is used for components where memory safety and performance are critical, such as the compute backend and tensor operations.

## Folder Structure

```
P2P-AI-Nodes/Rust/
├── src/              # Rust source files
└── lib/              # Library crates
```

## Prerequisites

- Rust 1.70 or later

## Build Instructions

```bash
cd P2P-AI-Nodes/Rust

# Build
cargo build

# Run tests
cargo test
```

### Install Rust

```bash
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh
```

## What to Implement

The Rust worker components need:
1. **Tensor operations**: Safe tensor math for inference
2. **Memory management**: Safe allocation/deallocation of model weights
3. **Backend interface**: Safe interface to inference backends

## Why Rust?

Rust is used for components where:
- Memory safety is critical (no buffer overflows)
- Performance matters (low-level tensor operations)
- Concurrency safety is needed (multi-threaded inference)
