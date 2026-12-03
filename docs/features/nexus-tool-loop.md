# Gateway Tool Loops on NEXUS Nodes (ADR-038 Phase E2)

Plan: [nexus-network-runtime-plan.md](nexus-network-runtime-plan.md) (Phase E2, ADR-033 N4). Built 2026-12-03 on top of Phase E1 (`model_engine: auto|ollama|nexus-proxy`, [nexus-model-engine.md](nexus-model-engine.md)).

## 1. Overview

When a P2P-AI gateway runs a tool-bearing workflow — either inline via `POST /v1/chat/completions` (`p2p.tools`) or durably via `POST /v1/agents/runs` — every step sends the workspace tool definitions and prior tool outputs to an attached node. When that node fronts Ollama with `nexus-proxy --profile p2p-ai`, NEXUS applies **ToolCard top-K routing** and **Data Airlock** compression transparently inside the node's local Ollama hop.

Phase E2 closes the end-to-end metering and routing loop in the Go node and Go gateway:

1. **Real `prompt_eval_count` propagation (`P2P-AI-Nodes/Go/internal/node/executor.go`, `P2P-AI-Gateways/Go/internal/gateway/node_attach.go`)**:
   - The Go node forwards Ollama / `nexus-proxy`'s reported `prompt_eval_count` (validated as a whole integer in `[0, 1e9]`) inside its `completed` job event alongside backend timings.
   - The Go gateway's `chatChunk` reads `final["prompt_eval_count"]` (validated in `[1, 1e9]`) so `usage.prompt_tokens`, key metering, and `inference.completed` events reflect actual post-ToolCard / post-Airlock tokens instead of a raw byte estimate. When a node omits `prompt_eval_count`, the fallback byte estimate now includes serialized `tools` bytes.
2. **Automatic `nexus-proxy` preference for tool loops (`P2P-AI-Gateways/Go/internal/gateway/agent_runs_exec.go`)**:
   - When `model_engine` is omitted or `"any"` and the step carries tool definitions (`len(tools) > 0`), `preferNexusInCluster` stably ranks `nexus-proxy` nodes ahead of plain `ollama` nodes **within each cluster tier** (`local`, `lan`, `edge`, etc.) after trust (`NIST AC-4`) and origin filtering.
3. **Explicit `model_engine` selection & engine-kind reporting (`agent_runs.go`, `agent_runs_api.go`, `chat_tools.go`, `server.go`)**:
   - Both `POST /v1/agents/runs` (`model_engine`) and `POST /v1/chat/completions` (`p2p.model_engine`) accept optional `"any"` (default), `"nexus-proxy"`, or `"ollama"`. Unknown or non-string values fail closed with HTTP `400 invalid_request`.
   - When an explicit engine is requested and no eligible node at or above the run's trust level matches it, the step fails closed with `no_eligible_node` (never falling back to another engine or a lower trust tier).
   - Run views (`GET /v1/agents/runs/{id}`), `inference.completed` events, and inline `p2p` chat responses expose `served_model_engine` (`"nexus-proxy"`, `"ollama"`, or `"mixed"`) — only the engine kind, never node names (`CWE-200`).

## 2. Architecture

```mermaid
flowchart LR
  C[Client] -->|"POST /v1/agents/runs or /v1/chat/completions (p2p.tools, optional model_engine)"| GW[Go Gateway]
  GW -->|"1. Enforce trust (NIST AC-4) & origin"| PLAN[Scheduler Plan]
  PLAN -->|"2. Filter model_engine OR prefer nexus-proxy in cluster"| NODE[Attached Go Node]
  NODE -->|"Signed run_inference + tools"| NP[nexus-proxy --profile p2p-ai]
  NP -->|"ToolCards + Data Airlock"| OL[Local Ollama]
  OL -->|"prompt_eval_count + tool_calls"| NP
  NP -->|"completed event (bounded prompt_eval_count)"| NODE
  NODE -->|"chatChunk uses real prompt_eval_count"| GW
  GW -->|"usage.prompt_tokens + served_model_engine"| C
```

## 3. How It Is Secure

| Control | Implementation | Standard |
|---|---|---|
| Strict input validation | `model_engine` allow-listed to `"any"`, `"nexus-proxy"`, `"ollama"` (`400 invalid_request` otherwise); node-reported `prompt_eval_count` range-checked to whole integers in `[0, 1e9]` on the node and `[1, 1e9]` on the gateway before use | CWE-20, OWASP ASVS V5.1, NIST SI-10 |
| Trust boundary invariance | `g.plan(..., need)` and origin filtering always run **before** `filterNodesByEngine` and `preferNexusInCluster`; an untrusted `nexus-proxy` node is never selected for a `trusted` or `private` run (`no_eligible_node` fail-closed) | NIST AC-4, SC-24, CWE-636 |
| Write-tool approval invariance | Write tools (`write_file`, etc.) continue to pause in `pending_approval` requiring owner `arguments_sha256` confirmation on `nexus-proxy` nodes identically to plain Ollama nodes | NIST AC-3, OWASP LLM06 |
| Least disclosure | `served_model_engine` and `inference.completed` events expose only `"nexus-proxy"`, `"ollama"`, or `"mixed"` — never peer IDs or node names | CWE-200, CWE-532 |
| Measurement harness safety | `scripts/measure_nexus_tool_savings.py` enforces loopback-only URLs (`CWE-918`), disables HTTP redirects (`CWE-522`), caps response reads at 16 MiB (`CWE-400`), writes ephemeral bearer tokens to a temp file cleaned up in `finally`, and never logs secrets or local paths (`CWE-532`/`CWE-798`) | CWE-400, CWE-522, CWE-532, CWE-918 |

## 4. Measured Real-PC Token Savings (2026-12-03)

Measured on the Windows PC with real local Ollama (`http://127.0.0.1:11434`) fronted by release `nexus-proxy.exe --profile p2p-ai` (`engine_version: 0.1.0`, `--top-k-tools 3`, `--airlock-threshold 200`) using `scripts/measure_nexus_tool_savings.py` on an identical 2-step gateway workspace tool loop (14 `fs-workspace` tool schemas + ~6 KiB `read_file` tool output on step 2). Archived run: [`2026-12-03_092240Z_nexus-tool-savings_960f50e`](../../HistoryTest/runs/2026-12-03_092240Z_nexus-tool-savings_960f50e/RUN.md).

| Model | Step 1 Plain (`prompt_eval_count`) | Step 1 NEXUS | Step 1 Delta | Step 2 Plain (with ~6 KiB tool output) | Step 2 NEXUS (Data Airlock + ToolCards) | Step 2 Saved | 2-Step Total Plain | 2-Step Total NEXUS | 2-Step Net Saved |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `llama3.2:1b` | 1,130 | 1,522 | +392 (-34.69%) | 3,322 | **625** | **2,697 (81.19%)** | 4,452 | **2,147** | **2,305 (51.77%)** |
| `qwen2.5:3b` | 1,093 | 1,486 | +393 (-35.96%) | 4,841 | **1,639** | **3,202 (66.14%)** | 5,934 | **3,125** | **2,809 (47.34%)** |

*Note:* Step 1 carries no prior tool output yet, so NEXUS adds ~392 tokens of ToolCard/Airlock framing on the first short turn; once workspace tool output enters on Step 2, Data Airlock cuts Step 2 prompt tokens by **66.14%–81.19%** (and multi-step loops with repeated large reads save progressively more across steps 2..N).

## 5. Limitations & Verification Evidence

- **Limitations:**
  - `model_engine` selection currently applies to tool loops (`/v1/agents/runs` and `/v1/chat/completions` with `p2p.tools`); sharded pipeline engine selection (`engine: auto|nexus|cpp`) remains Phase E5.
  - On single-step runs with no large tool outputs, NEXUS framing adds ~390 prompt tokens on step 1; multi-step workspace runs with tool outputs past `--airlock-threshold` realize the net 47%–81%+ savings.
- **Test evidence (Windows PC, 2026-12-03):**
  - Go gateway full internal suite (`5/5` packages incl. `nexus_tool_loop_test.go`): [`2026-12-03_091854Z_gateway-go_960f50e`](../../HistoryTest/runs/2026-12-03_091854Z_gateway-go_960f50e/RUN.md)
  - Go node E2 timings & NEXUS tests (`TestAddBackendTimingsBounds`, `TestCompletedEventCarriesBackendTimings`, `TestNexus*`): [`2026-12-03_092239Z_node-go_960f50e`](../../HistoryTest/runs/2026-12-03_092239Z_node-go_960f50e/RUN.md)
  - Real Ollama + `nexus-proxy --profile p2p-ai` token-savings eval (`llama3.2:1b`, `qwen2.5:3b`): [`2026-12-03_092240Z_nexus-tool-savings_960f50e`](../../HistoryTest/runs/2026-12-03_092240Z_nexus-tool-savings_960f50e/RUN.md)
