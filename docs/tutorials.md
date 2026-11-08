# Tutorials — P2P Network GPU

Getting started tutorials for developers, operators, and end users.

---

## Tutorial 1: Getting Started — Run the Gateway with Local Ollama

**Goal:** Run the Go reference gateway on your own machine, in front of your local Ollama, and send an inference
request through the Ollama- and OpenAI-compatible API. This is the quickest development setup. In the real network the
gateway has no Ollama of its own and nodes attach to it instead (Tutorial 6, [DEPLOYMENT.md](../DEPLOYMENT.md)).

(Rewritten 2026-11-08. The old version built `p2p-ai-model-network/gateway`, a legacy gateway that no longer compiles
and has been removed.)

**Prerequisites:**
- Go (the version in `P2P-AI-Gateways/Go/go.mod`)
- Ollama installed and running (`ollama serve`)
- A model pulled, for example `ollama pull llama3.2:1b`

### Step 1: Build the gateway

```bash
cd P2P-AI-Gateways/Go
go build -o gateway ./cmd/gateway
```

### Step 2: Start the gateway

```bash
# SECURITY: a real deployment takes the admin key from a secrets manager. This one is for your machine only.
export GATEWAY_ADMIN_KEY="$(python3 -c 'import secrets; print(secrets.token_urlsafe(24))')"
export GATEWAY_OLLAMA_URL=http://127.0.0.1:11434   # development only: the gateway uses your local Ollama directly
export GATEWAY_ATTACHMENT_DIR=./data/attachments     # writable folders (the defaults are the container paths)
export GATEWAY_WORKSPACE_DIR=./data/workspaces
./gateway                                            # listens on 127.0.0.1:8080
```

The gateway refuses to start without an admin key of at least 16 characters, and refuses plain HTTP on a
non-loopback address unless TLS is configured ([P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) section 1).

### Step 3: Send requests

```bash
H="Authorization: Bearer $GATEWAY_ADMIN_KEY"

curl -s http://127.0.0.1:8080/health                     # no key needed
curl -s -H "$H" http://127.0.0.1:8080/api/tags           # models the gateway can route to

# Ollama-compatible chat, one JSON answer
curl -s -H "$H" http://127.0.0.1:8080/api/chat -d '{
  "model": "llama3.2:1b", "stream": false,
  "messages": [{"role": "user", "content": "Hello, P2P network!"}]}'

# Ollama-compatible chat, streamed as NDJSON (one JSON object per line)
curl -N -H "$H" http://127.0.0.1:8080/api/chat -d '{
  "model": "llama3.2:1b",
  "messages": [{"role": "user", "content": "Explain distributed GPU networks in 3 bullets"}]}'

# OpenAI-compatible chat, streamed as server-sent events
curl -N -H "$H" http://127.0.0.1:8080/v1/chat/completions -d '{
  "model": "llama3.2:1b", "stream": true,
  "messages": [{"role": "user", "content": "Hi"}]}'
```

For anyone other than yourself, create a user key with a monthly token cap instead of sharing the admin key:
`curl -s -H "$H" -X POST http://127.0.0.1:8080/v1/admin/keys -d '{"name":"alice","monthly_token_cap":100000}'`.

### Success criteria

- [ ] `/health` returns `{"status":"ok",...}`
- [ ] `/api/tags` lists the model you pulled
- [ ] `/api/chat` returns an answer, and streams one when `stream` is left out
- [ ] A request without the `Authorization` header gets 401

---

## Tutorial 2: Run the C++ Runtime Tests (Project A)

**Goal:** Build and run the distributed runtime test suite.

**Prerequisites:**
- g++ >= 12 installed
- make installed

### Step 1: Build and Test

```bash
cd distributed-ai-model-network
make test
```

### Expected Output

```
PASS: 66 checks passed, 0 failed
```

### Step 2: Run the Smoke Demo

```bash
make smoke
```

### Expected Output

```
stage0=0..39 peer=peer-a
stage1=40..79 peer=peer-b
PASS: two-stage pipeline output == single-backend output
```

### What the Tests Cover

| Test | What it verifies |
|------|-----------------|
| `test_framing` | Frame encode/decode, magic, version, CRC, truncation, payload cap, sequence replay/gap |
| `test_tensor` | Tensor descriptor validation, overflow checks, dtype validation, size caps |
| `test_plan_authorization` | Plan structure, trusted gateways, TTL, expiry, signature, digest allowlist, device assignment, replay cache |
| `test_planner` | Capacity-aware partitioning, latency limits, heterogeneous devices, insufficient capacity |
| `test_session_and_pipeline` | Session state machine, 2-stage pipeline equals single backend, cancel, fail-safe |
| `test_credit_window` | Credit consume/grant/cap/exhaust |
| `test_channel_send_round_trip` | Frame encoding to mock transport |
| `test_channel_recv_round_trip` | Frame decoding from mock transport |

---

## Tutorial 3: Add an API Route to the Gateways

**Goal:** Add an endpoint the same way in every gateway, so clients see one API whatever language the gateway
operator runs.

(Rewritten 2026-11-08. The old version added an `Adapter` to the legacy `p2p-ai-model-network/gateway`, which has been
removed. The current gateways have no adapter interface: work goes to nodes, and nodes talk to Ollama.)

### Step 1: Describe it in the spec

Add the route to the endpoint table in [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) section 3: method,
path, who may call it (API key, admin key, node token) and the response. Every gateway follows that file.

### Step 2: Implement it in the Go reference gateway

1. Add the route in `P2P-AI-Gateways/Go/internal/gateway/server.go`, next to the routes of the same kind.
2. Authenticate first (`g.auth(...)`), then validate the input with allow-lists (type, length, range), then do the work.
3. Return errors with `newErr(status, message, code)`. The message is shown to the client, so it must never contain
   internals; the code is a constant and also becomes a metrics label.
4. If the route belongs to a metrics route class (inference, models, admin, ...), add it to `classifyRoute` in
   `metrics.go`; otherwise it is counted as `other`.

### Step 3: Test it

Add tests next to the existing ones (`go test -race ./...`): the normal case, and the hostile ones: no key, a wrong
key, a user key on an admin route, oversized and malformed bodies.

### Step 4: The other gateways and the docs

Port the route to the Python (`p2p_gateway/server.py`), TypeScript (`src/server.ts`) and Rust (`src/server.rs`)
gateways with the same tests, or mark it **Go gateway only** in SPEC.md. Then update `docs/CHANGELOG.md`, and
`docs/SECURITY-LOG.md` if the route changes who can do what.

---

## Tutorial 4: Run the C++ Data Plane Channel

**Goal:** Test the TCP data channel with mock transports.

**Prerequisites:**
- g++ >= 12 installed

### Step 1: Build and Test

```bash
cd distributed-ai-model-network
make test
```

The test suite includes channel tests:
- `test_credit_window` — credit consume/grant/cap/exhaust
- `test_channel_send_round_trip` — frame encode → mock transport → field verification
- `test_channel_recv_round_trip` → mock transport → decode → activation round-trip

### Step 2: Examine the Channel Code

```cpp
// runtime/include/p2pgpu/tcp_channel.hpp

// Transport interface — swap in mTLS/AEAD without changing Channel
class Transport {
 public:
  virtual Result<Unit> connect(const std::string& host, uint16_t port,
                               int connect_timeout_ms = 5000) = 0;
  virtual Status send(const uint8_t* data, size_t n) = 0;
  virtual Result<size_t> recv(uint8_t* buf, size_t capacity,
                              int recv_timeout_ms = 5000) = 0;
  virtual void close() = 0;
  virtual bool is_encrypted() const = 0;
};

// CreditWindow — bounds in-flight bytes per channel (CWE-400)
class CreditWindow {
 public:
  bool consume(uint64_t bytes);  // Returns false if insufficient credits
  void grant(uint64_t bytes);    // Receiver grants credits after processing
  uint64_t credits() const;
  bool exhausted() const;
};

// Channel — framed send/recv over any Transport
class Channel {
 public:
  Status send_frame(MsgType type, uint64_t sequence,
                    const std::vector<uint8_t>& payload);
  Result<Frame> recv_frame(int recv_timeout_ms = 5000);
};
```

### Security Note

`PlainTcpTransport` is **unencrypted and unauthenticated** — DEV ONLY.
Replace with an mTLS/AEAD `Transport` implementation before any untrusted
network use.

---

## Tutorial 5: Contribute a New Feature

**Goal:** Submit your first contribution to P2P Network GPU.

### Step 1: Fork and Clone

```bash
git clone <your-fork-url>
cd P2P-AI
```

### Step 2: Create a Branch

```bash
git checkout -b feature/your-feature-name
```

### Step 3: Make Changes

Follow the coding standards in `CLAUDE.md`:
- Every file needs a header with purpose, inputs/outputs, trust boundaries, security controls
- Every security-relevant line tagged with `SECURITY:`
- Error states must be explicit (`Result<>`/`Status`)
- No arbitrary remote execution (typed operations only)
- Model identity = cryptographic digest, never name

### Step 4: Add Tests

- Add positive and negative/security tests
- For C++: add to `runtime/tests/test_runtime.cpp`
- For Go: add `_test.go` files alongside your package

### Step 5: Update Documentation

- Update `TODO.md` and `CHANGELOG.md`
- Add feature docs to `docs/features/`
- Update `STATUS.md` if you're a maintainer

### Step 6: Submit

```bash
git add .
git commit -m "feat: describe your change"
git push origin feature/your-feature-name
```

Open a pull request. Maintainers will review for security, correctness, and
documentation completeness.

---

## Tutorial 6: Deploy a Worker Peer (a node)

**Goal:** Contribute GPU/CPU resources to a P2P-AI gateway run by someone else.

> Rewritten 2026-11-08. The earlier text described a planned `ollama-p2p-worker` installer that was never built. Nodes exist today in five languages (Python, Go, Rust, TypeScript, C++) and run in Docker with the same settings.

### Step 1: Get three things from the gateway operator

* the gateway's node address, `https://<host>:8090`;
* the gateway's public key file, `gateway_public_key_hex` (not secret; compare it with `GET https://<host>:8090/v1/node/identity`);
* an enrollment token (secret).

### Step 2: Configure and start the node

```bash
cd deploy/peer-node
cp .env.example .env              # NODE_LANG, P2P_NODE_NAME, P2P_GATEWAY_NODE_URL, P2P_GATEWAY_ID, P2P_NODE_MODELS
mkdir -p gateway secrets
cp /path/from/operator/gateway_public_key_hex gateway/
printf '%s\n' '<token from the operator>' > secrets/enroll_token && chmod 600 secrets/enroll_token
docker compose --profile init run --rm model-init   # download the models once
docker compose up -d --build
```

If Ollama gets a GPU (the `deploy` block in the Compose file), also set `P2P_NODE_GPUS`, for example `nvidia:RTX 4090:24`.

### Step 3: Verify

```bash
docker compose logs -f p2p-node     # node starts, then heartbeats every few seconds
```
The operator sees the node as `<P2P_NODE_NAME>-<6 hex>` in `GET /v1/status`, or, with approval on, as "awaiting approval" in `GET /v1/admin/nodes/attached` until they approve it.

### Step 4: Models

The node serves only the models in `P2P_NODE_MODELS` that are present in its Ollama, and never downloads one because a job asked for it. Add a model by listing it, running `model-init` again and restarting the node.

Every setting and the security controls: [configuration/peer-node-compose.md](configuration/peer-node-compose.md). How the connection works: DEPLOYMENT.md, "How a node joins a gateway, in plain words".

---

## Tutorial 7: Configure Tiers and Apex Routing

**Goal:** Set up the gateway's routing tiers ("clusters") and its apex tier, and watch a request climb from lower
tiers to the apex.

(Rewritten 2026-11-08. The old version used command-line flags and request fields of the removed legacy gateway.
Tiers are configured with `GATEWAY_*` variables; the full rules are in
[P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) section 4.)

**Prerequisites:** the gateway from Tutorial 1, and two or more nodes with different amounts of VRAM attached
(Tutorial 6), so that more than one tier has a node.

### Step 1: Define the tiers

```bash
export GATEWAY_CLUSTERS=edge:0,mid:16,apex:64   # name:min_vram_gb, ascending; the last one is the apex
export GATEWAY_APEX_MIN_VRAM_GB=80              # optional: raise the apex minimum (for example 64 to 96)
export GATEWAY_ROUTING_MODE=climb               # climb (default) or tiered
./gateway
```

Each node joins the highest tier whose minimum is at most its VRAM; CPU nodes go to the lowest tier. With
`GATEWAY_NODE_REQUIRE_APPROVAL=true` the gateway uses the VRAM the admin approved, not the node's own claim
([features/node-approval.md](features/node-approval.md)). `GET /v1/status` (admin key) shows each tier and its nodes.

### Step 2: Climb mode

In `climb` mode the gateway tries the candidate nodes from the lowest suitable tier upwards and the first success
wins. A node that fails before sending anything makes the request move to the next node.

```bash
curl -s -H "$H" http://127.0.0.1:8080/api/chat -d '{"model":"llama3.2:1b","stream":false,
  "messages":[{"role":"user","content":"Quick question"}]}'
```

### Step 3: Tiered mode with apex synthesis

In `tiered` mode each lower tier with an online node gets a compressed copy of the conversation and writes short
notes; the apex tier gets the original messages plus those notes, marked as untrusted, and writes the answer. Choose
it for one request with a header:

```bash
curl -N -H "$H" -H "X-P2P-Mode: tiered" http://127.0.0.1:8080/v1/chat/completions -d '{"model":"llama3.2:1b",
  "stream":true,"messages":[{"role":"user","content":"Explain distributed GPU networks in detail"}]}'
```

The stream carries progress comments such as `: p2p {"job":"job-...","stage":"tier:edge",...}`. The response header
`X-P2P-Job-Id` names the job; `GET /v1/jobs/{id}` shows its stage, progress, ETA and the bytes before and after
compression.

### Step 4: Compression

Prompts are compressed before they go to lower tiers, and request bodies above a size are gzipped for nodes that
accept it:

```bash
export GATEWAY_CONTEXT_BUDGET_TOKENS=32768   # token budget for prompt compression
export GATEWAY_COMPRESS_MIN_BYTES=1024       # gzip node request bodies above this size
```

### Success criteria

- [ ] `GET /v1/status` shows your nodes in the tiers you expect
- [ ] A `tiered` request shows `tier:...` stages before `final` in its progress comments
- [ ] `GET /v1/jobs/{id}` shows `bytes_sent` smaller than `bytes_raw` for a long prompt
