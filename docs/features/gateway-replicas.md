# Design: several Go gateway replicas with attached nodes

* **Status:** design 2026-11-08. **Phase 1 built 2026-11-23** (`shared_nodes.go`: shared approvals and signing-key check). Phase 2 not built: run **one** gateway replica for the node port.
* **Source:** `docs/MASTER-TODO.md` section 1 ("An attached node is held by one gateway replica only ... Design what happens with several gateway replicas", "Share node approvals across gateway replicas").

## 1. Overview

With `GATEWAY_REDIS_URL` set, several Go gateway replicas behind one load balancer already share rate limits, usage caps, concurrency leases, API keys, HTTP-registered nodes and job status ([gateway-shared-state.md](gateway-shared-state.md)). **Attached nodes are the exception**: everything about them lives in the memory of the replica the node talks to (`node_attach.go`, `nodeAttach`):

| State | Where it lives today | Why it matters with several replicas |
|---|---|---|
| Pending hello (nonces for the auth signature) | `nodeAttach.pending` | `hello` on replica A, `auth` on replica B: B answers 401 "no pending hello" |
| Session token (SHA-256 digest) | `nodeAttach.sessions` | Heartbeat on B: 401, the node re-authenticates over and over |
| Capabilities, loaded models, last seen | `attachedPeer` | B does not know the node exists |
| Queue of signed commands | `attachedPeer.queue` | A user request on B cannot reach a node attached to A |
| Result and event channels of running jobs | `attachedPeer.results`, `.jobs` | Events posted to B never reach the request waiting on A |
| Routing entry | local `Registry`, deliberately never shared (`syncNode`) | Correct today: only A can deliver, so only A routes |
| Approvals | `approvalStore`, one file per replica | Approval on A is unknown to B |
| Command-signing key | `GATEWAY_NODE_KEY_FILE`, one per replica | Each replica creates its own key unless they share the file; a node trusts one public key |

So with a load balancer in front of the node port, attachment breaks. With replicas that each have their own address, each node works with the replica it is configured for, but a user request only sees the nodes of the replica it landed on.

## 2. Options

| | A. One attachment replica | B. Sticky nodes, replicas forward to each other | C. Shared session and queues in Redis (any replica serves any node) |
|---|---|---|---|
| How | API replicas scale; one replica (or an active/standby pair) owns the node port; API replicas send jobs to it over an internal authenticated call | A node stays on one replica (consistent hashing on peer id at the load balancer). Shared registry says which replica holds which node; a request on B is forwarded to A | Nodes poll anyway. Pending hellos, sessions, queues, events and approvals move to Redis; any replica can answer any node call; the waiting request reads events from Redis |
| Fits the protocol | Yes | Needs a load balancer that hashes on something inside the request (peer id is in the body, not the TLS layer) | Yes: NODE-SPEC is request/response polling, no long-lived connection |
| New trust boundary | Replica to attachment replica | Replica to replica | Replicas to Redis (already exists for keys and limits) |
| Failure of one replica | Attachment down until standby takes over | Its nodes re-attach elsewhere after a timeout | Nothing node-specific is lost; in-flight jobs on that replica fail and can be retried |
| Latency | One internal hop per job | One hop when the request lands on the wrong replica | One Redis round trip per poll and per event batch |
| Work | Small | Medium, and load balancer specific | Large |

## 3. Recommendation

**Phase 0 (now, documented):** one replica serves the node port. API-only replicas are fine as long as they do not take node traffic and route nothing to attached nodes (they have none). `deploy/gateway/compose.yml` runs one replica. This is the supported setup until phase 2.

**Phase 1: share what is cheap and security relevant.** Built 2026-11-23 as below, with two refinements: a version counter `P:nodeappr:ver` so replicas reload the hash only when it changed (checked every 2 s instead of a Redis read per routing decision; the last good copy is used for at most 30 s without Redis, then nobody is approved), and the approvals file is imported once (`HSETNX`, Redis wins) and then no longer written. Tests: `shared_nodes_test.go`.
* Approvals in Redis (`P:nodeappr` hash, peer id to JSON limits), written by the admin API on any replica, read by every replica on each routing decision, same validation as the file today. Closes the "approvals per replica" accepted risk.
* One command-signing key for all replicas, from a secrets manager (Vault, Kubernetes or OpenShift secret with encryption at rest), mounted read-only as `GATEWAY_NODE_KEY_FILE`. Replicas must refuse to start if a replica with another public key is registered in Redis (`P:nodekey`), so a misconfigured replica cannot sign jobs nodes reject.

**Phase 2: option C, stateless attachment.**
* `P:hello:<peer>`: pending hello nonces, 60 s TTL, deleted atomically on use (one-time, CWE-294).
* `P:nodesess:<sha256(token)>`: peer id and expiry; only digests stored (CWE-256).
* `P:nodepeer:<peer>`: capabilities, loaded models, last seen (Redis clock), like the HTTP registry.
* `P:nodeq:<peer>`: Redis list of **already signed** envelopes. A heartbeat on any replica pops at most `commandsPerHeartbeat` with one Lua script, so a command is delivered once.
* `P:jobev:<job>`: Redis stream of events per job, bounded (`MAXLEN`), 10 min TTL. The replica that holds the user's request reads it with `XREAD BLOCK`; `command_result` goes to `P:cmdres:<command>` the same way.
* Routing: every replica routes to every attached, approved node from the shared registry, as for HTTP nodes today.
* Fencing: each job has a lease (like `shared_leases.go`); a replica that dies stops renewing, and the job fails after the lease TTL instead of hanging.
* Scheduling: attached nodes then use the shared GPU memory reservations and operator states that HTTP-registered nodes already use (`shared_sched.go`, 2026-11-09; [gateway-scheduler.md](gateway-scheduler.md) section 2.8), so replicas cannot together over-commit an attached node's GPU.

**Not chosen:** B, because it ties correctness to load balancer configuration, and the peer id is only visible after TLS termination and body parsing.

## 4. How it stays secure

| Threat | Control | Reference |
|---|---|---|
| Redis read by an attacker | Only token digests, signed envelopes and job events are stored; no private key, no enrollment token. Redis over TLS (`rediss://`) with ACLs, on a private network | CWE-256, CWE-319, NIST SC-8, SC-28 |
| Redis written by an attacker | Equivalent to compromising the gateway (it could queue envelopes, but cannot sign new ones: the signing key never goes to Redis). Every record read back is validated again, as `shared_registry.go` does | CWE-345, CWE-20 |
| Replay of a queued command | Commands keep their 60 s lifetime and one-time nonce; nodes check both | CWE-294 |
| Double delivery | Pop with one Lua script; nodes deduplicate by command id | CWE-362 |
| Unbounded growth | Per-peer queue cap, stream `MAXLEN`, TTL on every key, caps on peers and pending hellos as today | CWE-770, NIST SC-5 |
| Redis down | Fail closed: node calls get 503 and nodes retry; no fallback to unsigned or local-only state | CWE-636 |
| Replicas with different signing keys | Start-up check against `P:nodekey` | NIST SP 800-57 |

## 5. How to use it today

* Run one gateway replica for nodes: `deploy/gateway/compose.yml` as shipped.
* If you need more API capacity, add API replicas with `GATEWAY_NODE_LISTEN` empty behind a load balancer for port 8080 only. They do not reach attached nodes, so this only helps for HTTP-registered nodes and admin traffic until phase 2. Do not put a load balancer in front of port 8090.

## 6. Limitations and known risks

* Until phase 2, attached nodes serve only requests that land on their replica: one replica is a single point of failure for node traffic. Mitigation: restart policy, fast health checks, and nodes re-attach automatically when the gateway comes back.
* Phase 2 adds Redis to the latency of every poll. The latency roadmap's stage 0 measurements (first-token time, per-hop latency) should be taken before and after.

## 7. Tests to write with phase 1 and 2

* Two replicas, one Redis: hello on A and auth on B; heartbeat alternating A/B; user request on B for a node polling A; events on A for a request on B.
* Approve on A, route on B; revoke on B, dispatch refused on A within one sync interval.
* Replica with a different signing key refuses to start.
* Redis stopped mid-job: 503 to the node, job error to the user, no hang past the lease TTL.
* Kill a replica mid-job: the job fails after the lease TTL; the node keeps working through the other replica.
