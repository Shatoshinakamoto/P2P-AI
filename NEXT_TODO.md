# P2P Network GPU — Next TODO List

This document outlines the next set of tasks to polish the project and prepare it for production use. Items are ordered by priority.

## 🔴 Phase 1: Critical (Must Have Before Release)

### 1. Complete Go Gateway Compilation
- [ ] Get Go toolchain available on development machine
- [ ] Compile gateway: `go build ./cmd/gateway/`
- [ ] Run Go tests: `go test ./...`
- [ ] Fix any compilation errors

### 2. Complete C++ Runtime Compilation
- [ ] Get g++ toolchain available
- [ ] Compile with production flags: `make test smoke`
- [ ] Link with production libraries: libsodium, OpenSSL, libzstd, liblz4
- [ ] Fix any compilation errors

### 3. Frontend Build & Test
- [ ] Install Node.js dependencies: `cd web && npm install`
- [ ] Build frontend: `npm run build`
- [ ] TypeScript typecheck: `npm run typecheck`
- [ ] Run ESLint: `npm run lint`

### 4. Integration Testing
- [ ] Run integration test suite: `python3 test_integration.py`
- [ ] Fix any failing tests
- [ ] Document any known issues

### 5. Docker Deployment
- [ ] Build all Docker images: `docker-compose build`
- [ ] Start all services: `docker-compose up -d`
- [ ] Verify all services are healthy
- [ ] Test end-to-end inference through the full stack

---

## 🟡 Phase 2: Important (Should Have Before Public Release)

### 6. Complete C++ Native Backend
- [ ] Implement CudaBackend (CUDA implementation of ComputeBackend)
- [ ] Complete llama.cpp/GGML adapter (complete forward() implementation)
- [ ] Test with real GGUF model files
- [ ] Benchmark 1 GPU vs 2 GPU pipeline

### 7. Complete Go Worker
- [ ] Implement worker networking (mTLS to gateway)
- [ ] Implement worker policy enforcement
- [ ] Implement model manager (load/unload models)
- [ ] Implement job executor

### 8. Complete Frontend Features
- [ ] Complete AdminFleetView with full cluster management
- [ ] Complete PeersManager with model slot assignment
- [ ] Complete ModelsManager with model catalog
- [ ] Complete SettingsManager with API keys

### 9. Complete Protocol
- [ ] Implement version negotiation (HELLO/CHALLENGE)
- [ ] Implement peer identity (HELLO/CHALLENGE/REGISTER)
- [ ] Implement resource-policy schema
- [ ] Add protocol examples

---

## 🟢 Phase 3: Nice to Have (Before Public Beta)

### 10. Additional Language Implementations
- [ ] **Project A (C++ → Rust)**: Port core runtime to Rust
- [ ] **Project B (Go → Rust)**: Port gateway scheduler to Rust
- [ ] **Project B (Go → TypeScript)**: Port gateway API to TypeScript
- [ ] Document language-specific build instructions

### 11. Advanced Features
- [ ] Implement checkpoint/recovery for failed sessions
- [ ] Implement WAN scheduling (latency-aware)
- [ ] Implement tensor parallelism (all-reduce, all-gather, etc.)
- [ ] Implement hybrid parallelism (pipeline + tensor)

### 12. Monitoring & Observability
- [ ] Add Prometheus metrics endpoint
- [ ] Add distributed tracing (OpenTelemetry)
- [ ] Add structured logging
- [ ] Add health check endpoints

---

## 🔵 Phase 4: Future (Post-Release)

### 13. Public Network Features
- [ ] Trust domains (private/trusted/public)
- [ ] Reputation/health mechanisms
- [ ] Quotas/resource accounting
- [ ] Abuse reporting and revocation

### 14. Advanced Compression
- [ ] Adaptive compression based on network conditions
- [ ] Per-peer compression capability negotiation
- [ ] Compression metrics and monitoring

### 15. Advanced Scheduling
- [ ] Predictive scheduling based on history
- [ ] Geo-aware cluster selection
- [ ] Edge clustering

---

## 📋 Current Status by Component

| Component | Status | Next Step |
|-----------|--------|-----------|
| C++ Runtime (Project A) | Written, not compiled | Get g++, compile, test |
| Go Gateway (Project B) | Written, not compiled | Get Go, compile, test |
| Web Frontend | Written, not installed | Install Node.js, npm install, build |
| Docker Compose | Written | Test with docker-compose up |
| CI/CD Pipeline | Written | Test on GitHub Actions |
| Integration Tests | Written | Run against running services |
| Documentation | Complete | Review for clarity |

---

## 🎯 Definition of Done (First Public Release)

- [ ] All services compile and run
- [ ] Integration tests pass
- [ ] Docker Compose deploys successfully
- [ ] Web frontend accessible at http://localhost:3000
- [ ] Gateway API accessible at http://localhost:8080
- [ ] C++ runtime tests pass
- [ ] Security standards met (see CLAUDE.md)
- [ ] Documentation complete for new contributors

---

## 🤝 How to Contribute to Next TODO Items

1. Pick an item from the list above
2. Create a branch: `git checkout -b feature/your-feature-name`
3. Make your changes
4. Write tests for your changes
5. Run existing tests to ensure nothing breaks
6. Submit a pull request with a clear description

### Good First Issues
- Add missing unit tests
- Improve documentation comments
- Fix typos and formatting
- Add example configurations

### Good Second Issues
- Implement missing adapter methods
- Add new CLI commands
- Improve error messages
- Add performance benchmarks

### Good Third Issues
- Port components to Rust
- Implement WAN scheduling
- Add monitoring dashboards
