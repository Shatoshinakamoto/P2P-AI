# Two-node layer-sharded GGUF inference (MVP, NOT production, NOT public)

## Overview
One Qwen2 transformer is split across two nodes: node A (head) runs the token embedding and layers `[0,k)`;
node B (tail) runs layers `[k,N)`, the output norm, LM head and greedy argmax. Only f32 hidden states flow A→B and a
token id flows B→A. Each node loads only the tensors of its own layers (verified in the test: A 177 MB, B 245 MB of a
428 MB file).

## Why not llama.cpp RPC
Pinned llama.cpp (8642541b…) has no public layer-range API, and `tools/rpc/README.md` calls the RPC backend a
proof-of-concept that is "fragile and insecure; never run on an open network" (no auth, no encryption, raw tensor
payloads). It is **not used**. Instead `ggml_stage.cpp` implements the Qwen2 forward pass directly on the pinned ggml
(CPU only, f32 KV cache) and `stage_protocol.cpp` carries it over the existing framed `Channel`.

## How it works
```mermaid
sequenceDiagram
  participant G as Gateway (signs plan)
  participant A as Node A (stage 0)
  participant B as Node B (stage 1)
  G->>A: ExecutionPlan (Ed25519)
  A->>B: Open{plan} signed by A (seq 0)
  B->>B: verify A sig, ledger, gateway sig, TTL, digest, layer range
  B-->>A: Ack (signed)
  loop each token
    A->>B: Activation{n_past,hidden} signed (seq n)
    B-->>A: TokenEvent{pos,token} signed
  end
```

## How it is secure
- Every message: Ed25519 over domain `P2PGPU-STAGE-V1`|direction|type|session|seq|plan hash|body (CWE-345/347).
- Plan authorization via `authorize_plan` (trusted gateway, TTL, digest allow-list, own stage); layer range must match
  loaded stage.
- Replay: strict `SequenceGuard`, `n_past` continuity, in-memory replay cache and persistent `PlanLedger`
  (restart-safe, fail-closed). Forged Open does not burn a plan (signature checked before ledger add).
- Bounds before allocation: tokens/frame, context, embd, finite floats, channel payload cap.
- Plaintext transport refused unless `allow_plaintext_dev_only` (INSECURE — DEV ONLY).
- Standards referenced: CWE-20/294/319/345/347/770, NIST SP 800-53 SC-8/SC-13/IA-3/SI-10. Not a compliance claim.

## Limitations (honest)
- **No confidentiality** without mTLS: activations leak prompt content. Loopback/dev only; not exposed publicly.
- Exactly 2 stages, qwen2 only, greedy only, CPU only. CUDA/ROCm/Vulkan not touched (still fail-closed in PR #11 path).
- Both nodes need the model file. No mid-session migration. Not integrated with the gateway/web. Not production-ready.
- Tail compute is trusted for result correctness (a malicious tail can return wrong tokens; no verification).
- Numerics: f32 KV cache vs llama.cpp; output matched baseline for the tested prompt only.

## Use / tests
`ctest -R sharded_inference` (protocol tests always run with mock stages; real test needs
`-DP2PGPU_WITH_LLAMA=ON` and `P2PGPU_TEST_MODEL`, optionally `P2PGPU_TEST_MODEL_SHA256`).

## Dependencies / licenses
llama.cpp/ggml MIT, libsodium ISC, Qwen2.5-0.5B-Instruct Apache-2.0. Live CVE lookup not performed this iteration.

## Troubleshooting
Tail `recv() timed out`: raise `recv_timeout_ms` (CPU prefill can take seconds).
