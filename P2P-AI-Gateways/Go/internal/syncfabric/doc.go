// Package syncfabric is the building-block layer of the four-layer sync fabric (P2P-AI docs/brainstorm/07 TN-2,
// restructure plan NR-11): hybrid logical clocks, state-based CRDTs (last-writer-wins registers, observed-remove
// sets, a task board built from them), Merkle bucket digests for anti-entropy, and signed, replay-checked delta
// envelopes.
//
// Where it fits: cluster shards (autocluster.go), Dev-Orchestrators, gateway <-> federation hub and the master
// gateway all need to agree on inventories (L1) and plans/boards (L3) without a central lock. This package holds the
// pure, deterministic algorithms; wiring them to transports is a later step and is not done here, so nothing in the
// gateway imports this package yet (opt-in, no behaviour change).
//
// Inputs: local operations and remote states/envelopes. Remote input is untrusted: it must arrive inside a signed
// Envelope from a known member (envelope.go), and every merge is bounded.
// Outputs: merged states that converge: merges are commutative, associative and idempotent, so replicas that saw the
// same updates in any order, with duplicates, end in the same state (strong eventual consistency).
//
// Security controls:
//   - Ed25519 signatures over a domain-separated, length-prefixed encoding (CWE-345, CWE-347, NIST SC-8, SI-7).
//   - Per-writer monotonic sequence numbers reject replays and reordering attacks (CWE-294).
//   - Size caps on payloads, elements, fields and tags (CWE-400, CWE-770).
//   - The HLC refuses remote timestamps too far in the future, so one peer cannot push everyone's clock forward and
//     win every last-writer-wins race forever (CWE-20, clock-skew attack).
//   - No secrets are held here; callers pass keys in. Nothing is logged (CWE-532).
//
// Dependencies: Go standard library only (crypto/ed25519, crypto/sha256): no third-party code to vet.
package syncfabric
