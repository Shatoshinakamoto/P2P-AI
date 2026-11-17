# Project A docs index
- PROJECT_MEMORY.md -- durable facts/status | [../../docs/DECISIONS.md](../../../docs/DECISIONS.md) -- ADR-001..016, one copy for the whole repository (moved 2026-11-08) | ROADMAP.md -- M0..M8 | TODO.md -- progress
- CHANGELOG.md | SECURITY-LOG.md | TEST_RESULTS.md
- features/execution-plan-authorization.md | features/framing-and-replay.md | features/tcp-data-channel.md | features/gguf-inference.md
- ../BUILD.md | ../protocol/protocol-v0.2.md (handshake, policy, compression, checkpoint) | ../protocol/examples/frames.txt | ../protocol/examples/plan-v1.txt (gateway-signed plan vector, test-only key) | ../tools/interop_test.py (Python wire reference) | ../tools/make_tiny_qwen3moe.py (tiny random qwen3moe test fixture, root docs/commands/make-tiny-qwen3moe.md)
- features/sharded-inference.md - two-node layer-sharded GGUF MVP (dev-only)
- features/mtls-transport.md - TLS 1.3 mutual-auth data-plane transport (MtlsTransport client, MtlsListener server), loopback tests
- features/fuzzing.md - fuzz targets for every untrusted-input decoder (ctest replays on any compiler; libFuzzer + ASan + UBSan with Clang)
