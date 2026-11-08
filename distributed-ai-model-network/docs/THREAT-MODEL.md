# Threat Model — P2P Network GPU

## Threat Actors

| Actor | Motivation | Capability |
|-------|------------|------------|
| Malicious worker | Steal prompts, return incorrect results, resource exhaustion | Can observe model data and activations assigned to it, can return manipulated output |
| Compromised gateway | Unauthorized plan issuance, traffic analysis | Can sign execution plans, observe control plane metadata |
| Rogue peer | Sybil attacks, fake capability reports, DoS | Can create multiple identities, report false capabilities |
| Replaying client | Replay old requests, resource exhaustion | Can capture and resend network messages |
| Malicious model/artifact | Code execution, data exfiltration | Can supply malicious GGUF model files |
| Prompt injection via files | Model hijacking, data exfiltration | Can embed malicious instructions in attached files |
| Resource-exhaustion client | Denial of service | Can send excessive requests, large contexts, many concurrent jobs |
| Compromised administrator | Full system compromise | Can modify gateway configuration, revoke/enroll peers |

## Assets Protected

| Asset | Protection Level |
|-------|-----------------|
| Peer keys (Ed25519 private keys) | Critical — stored locally, never transmitted |
| Model artifacts (GGUF files) | High — integrity verified via SHA-256 digest |
| Prompts and attached files | High — encrypted in transit, untrusted content |
| Activations/KV state (in-flight) | High — encrypted via mTLS, worker-local at rest |
| Device resources (VRAM, RAM, CPU) | Medium — quotas and rate limits |
| User accounts and API keys | High — authentication and authorization |
| Plan-signing keys | Critical — stored offline/HSM, gateway-only access |
| Audit events | Medium — tamper-evident logging |

## Trust Boundaries

| Boundary | Protection | Residual Risk |
|----------|-----------|---------------|
| Client → Gateway | TLS 1.3, input validation, size limits | None significant |
| Gateway → Worker | mTLS, signed execution plans, worker-side policy | Compromised gateway can issue malicious plans |
| Worker → Worker | Direct mTLS, frame validation, credit flow control | Malicious worker can return incorrect activations |
| Worker local | Digest allowlist, model cap, context limits, temp/util limits | Worker operator can inspect assigned plaintext |

## Threat Mitigations

| Threat | Mitigation | Residual Risk |
|--------|-----------|---------------|
| Malicious worker returns incorrect output | Worker policy enforcement, trust profiles, no Byzantine tolerance claimed | Public workers can manipulate results — users must choose trust policy |
| Compromised gateway issues malicious plans | Worker independently validates signature, assignment, digest, expiry, local policy | Worker local policy limits impact but cannot eliminate gateway key compromise risk |
| Replay attacks | Sequence numbers, nonces, expiry, bounded replay cache | None significant |
| Sybil identities | Open enrollment with pending status, eligibility policy, rate limits | Public deployment requires additional Sybil resistance |
| Model supply-chain attack | SHA-256 digest verification, signed manifests, approved source policy | None significant if digest verification is enforced |
| Prompt injection in attachments | Treat file content as untrusted, system/developer/user role separation, bounded parsing | Document parser attack surface requires isolation |
| Resource exhaustion | Bounded framing, credits, max message size, context limits, concurrency limits | WAN deployment requires additional controls |
| Arbitrary remote execution | Typed operations only, no shell/exec/filesystem access | None significant if ADR-004 is enforced |

## Trust Profiles

| Profile | Description | Data Handling |
|---------|-------------|---------------|
| **private** | Peers explicitly controlled by same operator | Default for sensitive workloads |
| **trusted** | Operator-defined approved group with disclosed operators | Disclosed operators and policy |
| **public** | Independently operated peers; user explicitly opts in | Warning that assigned peers can inspect inputs/state |

The gateway-side design (how levels are assigned and enforced on every stage) is in
[../../docs/public-network.md](../../docs/public-network.md).

## What Is NOT Provided

- Confidential execution (encryption in transit only, not from worker)
- Proof of correct inference (no Byzantine fault tolerance)
- Verifiable model execution
- Censorship-resistant governance
- Anonymous client inference

## Security Checklist

- [ ] Threat actors identified and documented
- [ ] Assets identified and classified
- [ ] Trust boundaries defined
- [ ] Minimum controls applied (least privilege, explicit enrollment, TLS with peer authentication, signed short-lived plans, worker-side checks, content digest validation, quotas/backpressure, input and frame bounds, private/trusted scheduling, secrets outside source, sanitized security logs, dependency/SBOM scanning)
- [ ] Accepted risks documented (no authenticated transport in v0.1, no real signature scheme, no Byzantine tolerance)
