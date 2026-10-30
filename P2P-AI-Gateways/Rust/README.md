# P2P-AI-Gateways — Rust Getting Started Guide

Welcome to the Rust implementation of P2P-AI-Gateways (Project B)! Rust is used for memory-safe gateway components where safety is critical.

## What Is Project B in Rust?

Rust is used for gateway components where memory safety and performance are critical, such as the scheduler and policy enforcement.

## Folder Structure

```
P2P-AI-Gateways/Rust/
├── src/              # Rust source files
└── lib/              # Library crates
```

## Prerequisites

- Rust 1.70 or later

## Build Instructions

```bash
cd P2P-AI-Gateways/Rust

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

The Rust gateway components need:
1. **Scheduler**: Capability-based job placement
2. **Policy engine**: Worker-side authorization
3. **Session manager**: Track active inference sessions

## Why Rust?

Rust is used for gateway components where:
- Memory safety is critical (no buffer overflows in scheduler)
- Performance matters (low-latency scheduling decisions)
- Concurrency safety is needed (multiple workers connecting simultaneously)
