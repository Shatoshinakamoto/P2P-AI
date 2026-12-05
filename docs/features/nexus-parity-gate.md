# NEXUS Engine parity gate and pass list (ADR-038 E3)

Status: **built 2026-12-02, EXPERIMENTAL.** No model is on the pass list yet, and the node has no native-runtime
backend yet (that is E4), so nothing runs on `nexus-runtime` today. Plan: [nexus-network-runtime-plan.md](nexus-network-runtime-plan.md);
decisions ADR-033 N8 and ADR-038 X1 in [../DECISIONS.md](../DECISIONS.md).

## 1. Overview

The NEXUS Engine native runtime runs `.nexus` / `.nxm` copies of models without Ollama. On 2026-11-21 it failed 77 of
156 real-model checks, so the network must not trust it by default. Pheonix chose (X1): the Nexus proxy serves every
model, but the native runtime serves only models that **passed a parity gate** against Ollama on the same source model.

This phase builds that gate and the list of passes:

- `scripts/nexus_parity_gate.py run` compares the runtime with Ollama on one model and writes a result file.
- A passed result becomes an entry in `deploy/nexus/parity-pass-list.json` through `add`, in a reviewed pull request
  with the HistoryTest run as evidence.
- The Go node reads the list (`nexus_parity_list`) and tells the gateway which of its models passed.
- The Go gateway reads its own copy (`GATEWAY_NEXUS_PARITY_LIST_FILE`) and believes a node's claim only when its list
  confirms it. Operators see the confirmed models in `GET /v1/status`.

## 2. How it works

```mermaid
flowchart LR
  O[Ollama, model M] -- greedy answers --> S[nexus_parity_gate.py run]
  R[nexus-runtime, .nexus copy of M] -- greedy answers --> S
  S -- result.json, verdict pass --> A[nexus_parity_gate.py add]
  A --> L[deploy/nexus/parity-pass-list.json<br/>reviewed PR + HistoryTest run]
  L --> N[Go node: nexus_parity_list]
  L --> G[Go gateway: GATEWAY_NEXUS_PARITY_LIST_FILE]
  N -- "caps nexus.parity_models [{model, digest}]" --> G
  G -- "confirmed only: nexus_parity_models" --> ST[GET /v1/status]
```

**The checks** (all must pass; there is no score):

| Check | Rule |
|---|---|
| Tokens | Six fixed prompts, greedy (`temperature 0`, `top_k 1`, `seed 42`), 32 tokens by default: the runtime's text must equal Ollama's, apart from surrounding whitespace. Ollama's API gives no token ids, so equal text stands in for equal tokens. |
| Answers | Each prompt has a known answer; the runtime must be right wherever Ollama is right. |
| Tool calls | One prompt with a `get_weather` tool: the runtime must make the same calls with the same arguments. If Ollama makes no call, nothing is proven and the check fails. |

The prompts are the ones nexus-engine's `scripts/live-model-validation.py` uses, so results stay comparable between
the two repositories (Pheonix: always benchmark with the same model and prompts).

**An entry pins one exact build:** model tag, the Ollama digest of that tag, the NEXUS Engine `engine_version`, the
nexus-engine commit and the conversion policy. A match needs model, digest and engine version to be equal and the entry
unexpired (at most 180 days, default 90). A new Ollama build of the model or a new Nexus version needs a new run.

**Node:** while Nexus is in use, the capability record `nexus` also carries
`parity_models: [{"model": "...", "digest": "<64 hex>"}]` for the servable installed models that match an entry for
the handshake's `engine_version` (at most 64). Without a list the key is absent.

**Gateway:** at attach it keeps a claimed model only if the model is in the node's model list, the claim is well
formed, and its own list has the same model, digest and the node's `nexus_version`. The result is `NexusParity` on the
node entry, shown as `nexus_parity_models`. Routing does not use it yet: engine choice is E5, after the native backend
(E4).

Files: `scripts/nexus_parity_gate.py`, `deploy/nexus/parity-pass-list.json`, `scripts/testdata/nexus-parity/`,
`P2P-AI-Nodes/Go/internal/node/nexus_parity.go` (+ `config.go`, `node.go`), `P2P-AI-Gateways/Go/internal/gateway/nexus_parity.go`
(+ `config.go`, `core.go`, `node_attach.go`, `server.go`).

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A wrong-answering engine serves network traffic | Native runtime only for models on the list; a pass needs every check; a missing baseline fails | ADR-038 X1, NIST SI-7, CWE-636 |
| A pass carried over to another build | Entries pin model, Ollama digest and engine version; expiry at most 180 days | NIST SI-7, SA-11 |
| A node claims parity it does not have | The gateway's own reviewed list is the authority; the claim alone grants nothing | NIST AC-6, CWE-807 |
| A forged or careless list entry | Entries only via `add` from a passing result, in a reviewed PR with the HistoryTest run named in `evidence` | NIST CM-3, SSDF PS.1 |
| Malformed or hostile list | Exact keys (no case folding), allow-listed shapes, 256 entries, 256 KiB, no duplicates; bad file stops the node or gateway | CWE-20, NIST CM-6 |
| Injection into logs or the admin UI | Model names, versions and digests are allow-listed before they reach capabilities or status | CWE-117, CWE-79 |
| The gate script reaching other hosts | Loopback URLs only unless `--allow-remote` (then https); no redirects; bounded reads and timeouts | CWE-918, CWE-522, CWE-400 |
| Token leak | Runtime token only from a file, only in the Authorization header to `--runtime-url`, never in results or errors | CWE-798, CWE-532, CWE-214 |

Formal compliance with any standard needs an assessment; these controls follow the project's secure development rules.

## 4. How to use it

Run Ollama with the model and a NEXUS Engine native runtime serving its `.nexus` copy (see nexus-engine
`docs/features/nexus-runtime.md`), both on this computer. Then:

```sh
python3 -I scripts/nexus_parity_gate.py run \
  --model qwen2.5:0.5b --runtime-model qwen2.5-0.5b-q8_0 \
  --runtime-url http://127.0.0.1:11436 --out /tmp/parity-qwen.json
```

Exit 0 means pass. Archive the run with `scripts/history_test.py` (the result file goes in `results/`), then add it:

```sh
python3 -I scripts/nexus_parity_gate.py add --list deploy/nexus/parity-pass-list.json \
  --result /tmp/parity-qwen.json --evidence 2026-12-02_101500Z_nexus-parity_abcdef1 \
  --nexus-ref <40-hex nexus-engine commit> --policy q8_0
python3 -I scripts/nexus_parity_gate.py check deploy/nexus/parity-pass-list.json
```

Point the node and gateway at the list:

- Node `node.json`: `"nexus_parity_list": "parity-pass-list.json"` (relative to the config file is allowed).
- Gateway: `GATEWAY_NEXUS_PARITY_LIST_FILE=/data/parity-pass-list.json`.

Every option: [../commands/nexus-parity-gate.md](../commands/nexus-parity-gate.md). Every key:
[../files/nexus-parity-pass-list.md](../files/nexus-parity-pass-list.md).

## 5. Dependencies

None added. The script uses the Python standard library; node and gateway use the Go standard library.

## 6. Limitations and known risks

- Equal text is a proxy for equal tokens (Ollama's API has no token ids). Two engines could tokenize differently and
  still print the same text; the gate accepts that.
- Six prompts and one tool call are a smoke-level parity check, not a quality benchmark. It catches the broken
  outputs seen on 2026-11-21; it cannot prove equal quality on every prompt.
- Greedy decoding on different kernels can differ by floating-point rounding, so an honest engine may fail. That keeps
  the gate strict (fail closed); a looser rule would need a new decision.
- Expiry is checked when a node attaches (gateway) or reports capabilities (node); an entry that expires while a node
  stays attached stays shown until the node re-attaches. It grants nothing yet, so this is display only.
- The volunteer stack does not mount the list yet; set the keys by hand. That comes with E4/E5, when the list starts
  to matter for routing.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| `Ollama does not list 'x' with a sha256 digest` | Pull the model in Ollama first; the gate never pulls. Use the exact tag. |
| `... is not a loopback address` | Run the gate on the computer that runs both engines, or use `--allow-remote` with https. |
| Tool-call check: `Ollama made no tool call` | The model does not call tools; it cannot pass. Pick a tool-capable model. |
| Node start: `nexus_parity_list ...` / gateway start: `nexus parity pass list` | Run `check` on the file; it names the entry and field. |
| `nexus_parity_models` missing in the status | The node is not on `nexus-proxy`, its engine version differs from the entry, the digest differs, or the entry expired. |

## 8. Test evidence

- Script: `scripts/test_nexus_parity_gate.py` (fake engines on loopback: pass, every fail path, token handling,
  redirects, URL policy, list rules, `add`), plus the node (`nexus_parity_test.go`) and gateway (`nexus_parity_test.go`)
  readers on the shared vectors, and the full Go node and gateway suites. Cloud runs, all pass:
  - [HistoryTest/runs/2026-12-02_005549Z_nexus-parity-script_7e8a570](../../HistoryTest/runs/2026-12-02_005549Z_nexus-parity-script_7e8a570/RUN.md) (script, 24 tests)
  - [HistoryTest/runs/2026-12-02_005559Z_node-go_7e8a570](../../HistoryTest/runs/2026-12-02_005559Z_node-go_7e8a570/RUN.md) (Go node, all packages)
  - [HistoryTest/runs/2026-12-02_005958Z_gateway-go_1220d1a](../../HistoryTest/runs/2026-12-02_005958Z_gateway-go_1220d1a/RUN.md) (Go gateway, all packages, after the config-schema fix)
- Not yet run: a real model through `run` (needs a native-runtime build serving a `.nexus` copy; first candidate
  qwen2.5 0.5B on the PC CPU, same model as earlier rounds).
