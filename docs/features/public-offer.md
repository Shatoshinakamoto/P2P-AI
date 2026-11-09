# Public network, offer side: joining an open hub

Phase 3c-2 of the decentralized network ([ADR-021](../DECISIONS.md), [design](decentralized-network-design.md) section 4.2).

## 1. Overview
A gateway can lend capacity to the public network by joining an **open** federation hub ([public-consume.md](public-consume.md))
without a token. Its nodes then serve strangers' requests, but only nodes whose operators turned on `serve_public_network`.

## 2. How it works
- `GATEWAY_FEDERATION=on` with `GATEWAY_FEDERATION_OPEN=true`, `GATEWAY_FEDERATION_URL` and `GATEWAY_FEDERATION_HUB_KEYS` (take both from the hub's advertisement:
  `hub_url`, `hub_public_key`). No token file (setting one is a start-up error).
- The member joins as before (key proof, signed commands, rebuilt answers), but sends no `Authorization` header.
- Every request from the hub gets `origin: public_network`. The gateway uses only nodes that reported `serve_public_network: true`
  in their capabilities (a node that reports nothing counts as false), and the signed command carries the origin, so the node refuses it too if it did not opt in.
- No eligible node: the request fails with `no_eligible_node`; it never falls back to a node that did not opt in.
- Set `GATEWAY_FEDERATION_MIN_NODE_TRUST=public` to let public-trust nodes serve (the default `trusted` only uses trusted ones).

## 3. How it is secure
Two opt-ins (the operator joins; each node opts in), fail closed (CWE-636), nothing widened by a node's claim (CWE-807: the claim can only reduce exposure),
origin in the signed command (CWE-345), federation quotas and caps apply, only plain chat crosses (see federation docs).

## 4. How to use it
```
GATEWAY_FEDERATION=on
GATEWAY_FEDERATION_OPEN=true
GATEWAY_FEDERATION_URL=https://hub.example.org:9443
GATEWAY_FEDERATION_HUB_KEYS=<hub_public_key from the advertisement>
GATEWAY_FEDERATION_KEY_FILE=/data/fed-member.key
GATEWAY_FEDERATION_MIN_NODE_TRUST=public
```
On the node: `serve_public_network: true`.

## 5. Dependencies
None new.

## 6. Limitations and known risks
- Choosing the hub from discovery automatically (ranking by latency) is not built yet; the operator copies the hub address and key.
- Only the Go node reports `serve_public_network` today; the other four nodes will not receive public work until they report it.
- A hub is a stranger: it sees prompts in plain text, and a malicious hub can send abusive prompts. Quotas and the federation caps bound the load.

## 7. Troubleshooting
`enrollment_refused`: the hub is not open. `no_eligible_node`: no node reports `serve_public_network: true` at the allowed trust level.
