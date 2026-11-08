# ADR-0001: NodeBridge lifecycle (port node attachment or retire the bridge)

* **Status:** Accepted, option A (2026-11-08), by the project's default rule: the maintainer was asked and option A applies until they choose otherwise. Changing it means updating this ADR.
* **Deciders:** the maintainer
* **Sources:** NEXT_TODO P1.4 ("versioned protocol ownership ADR") and 8.1, `docs/MASTER-TODO.md` section 1, `P2P-AI-Gateways/NodeBridge/README.md`

## Context

Nodes speak NODE-SPEC (`P2P-AI-Nodes/spec/NODE-SPEC.md`): they call out to `/v1/node/{hello,auth,capabilities,heartbeat,events,command_result}` and run only Ed25519-signed jobs. The gateways speak the older gateway contract (`P2P-AI-Gateways/SPEC.md`: `/v1/nodes/register|heartbeat`, with the gateway calling `<endpoint>/api/chat` under HMAC).

**NodeBridge** (`P2P-AI-Gateways/NodeBridge`, about 520 lines of Python) translates between the two. Since 2026-11-07 the **Go gateway** does the same job in process on its node port (`GATEWAY_NODE_LISTEN`, about 1,000 lines in `node_attach.go` plus 400 for approval), and no Compose file starts NodeBridge any more. Since 2026-11-08 the Go gateway also has node approval, and since this change it has a public Compose file with TLS on the node port.

The other three gateways (Python, TypeScript, Rust, together about 5,400 lines) still have no node port, so they reach nodes only through NodeBridge. Today NodeBridge is used only by the host test matrix (`scripts/e2e-matrix.*`, `scripts/e2e_tiers.py`).

NodeBridge as it stands has gaps the Go gateway does not: no TLS (its README says to put a reverse proxy in front), no per-IP hello rate limit, in-memory single process, no node approval, and it labels a normal Ollama worker in a way that can be mistaken for a sharded runtime worker (NEXT_TODO P1.4).

## Options

| | A. Retire NodeBridge from deployments (freeze, test-only, then delete) | B. Port node attachment to Python, TypeScript and Rust, then delete NodeBridge | C. Keep NodeBridge as a supported service |
|---|---|---|---|
| Work now | Small: mark it frozen and test-only, keep the matrix running | Large: about 1,400 lines of Go behaviour (attach, signing, approval, bounds) per language, three times, plus tests | Large: TLS, rate limits, approval, replicas, all in the bridge |
| Production surface | One gateway (Go) and no extra network service | Four gateways to secure and keep equal | Go gateway plus a second network service to secure and operate |
| Risk | The other gateways cannot serve real nodes until ported | Drift between four implementations of a security boundary | Two code paths for the same boundary (Go in process, bridge) |
| Fits the language plan | Yes: ports wait for the shared conformance suite (golden frames, signed plans) | Only once that suite exists | Works against it |

## Decision: A

1. The **Go gateway is the only production gateway** for node attachment. Every Compose file, the public gateway file and the peer-node installer target it.
2. **NodeBridge is frozen and test-only.** No new features; security fixes only. It must never be exposed beyond loopback or a private test network, and no deployment document may describe it as a way to run a gateway.
3. The Python, TypeScript and Rust gateways stay **reference implementations** for the API until each gets built-in attachment that passes the shared conformance suite (`docs/language-roadmap.md`: golden NODE-SPEC frames, signature vectors, approval and bounds tests). A port is a normal feature per language, in any order.
4. **NodeBridge is deleted** when no test needs it: either all three gateways attach natively, or the host matrix drops the non-Go gateways for node traffic.

## Consequences

* Security work on node attachment (TLS, approval, replicas, attestation) is done once, in Go.
* `scripts/e2e-matrix.*` keeps exercising NodeBridge with the Python, TypeScript and Rust gateways on loopback, so the protocol stays covered across languages until the ports land.
* The NodeBridge README already says "legacy adapter"; it gains a pointer to this ADR. P1.4's "NodeBridge horizontal-scaling strategy" and "bridge TLS/mTLS" items become void under A (they apply to the Go node port instead: [features/gateway-replicas.md](../features/gateway-replicas.md), [configuration/gateway-compose.md](../configuration/gateway-compose.md)).
* If the maintainer picks B or C instead, this ADR is updated and the work is added to `docs/MASTER-TODO.md` section 1.

## Security notes

Option A shrinks the attack surface (NIST SP 800-53 CM-7, SA-8 least functionality and secure design) and keeps one implementation of an authentication boundary (CWE-287/CWE-306 risks are reviewed once). It does not by itself make any gateway compliant with a standard.
