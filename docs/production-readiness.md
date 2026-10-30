# Production Readiness Checklist

Passing library tests is not the same as a deployable public service. Current state: **not production ready.**

| Area | Required before public launch | State |
|---|---|---|
| Build | All components compile in CI on clean machines | ⬜ never compiled |
| Tests | Unit, integration (`test_integration.py`), 2-machine distributed test | 🟡 unit tests exist |
| AuthN/Z | Password hashing (Argon2id), signed sessions, API keys, real role model | ⬜ see [security-model.md](security-model.md) |
| Limits | Fail-closed rate limit, caps, per-IP flood control in the gateway | 🟡 |
| Transport | TLS on gateway, mTLS control plane, TLS pin verification | ⬜ |
| Enrolment | HELLO/CHALLENGE/REGISTER + version negotiation | ⬜ |
| Inference | Real backend (llama.cpp/CUDA) behind the stage runner; real peer registry | ⬜ stub |
| API | OpenAI-compatible + tool-call surface; full Ollama subset | ⬜ |
| Ops | Metrics, tracing, structured logs, health, backups | ⬜ |
| Supply chain | SBOM, pinned deps, vulnerability scans, LICENSE | ⬜ |
| Docs | Tutorials, API, build, security | ✅ this docs set |

Full prioritized plan: [../NEXT_TODO.md](../NEXT_TODO.md).
