# 02 · Built-in benchmark, "Auto" configuration and a universal model recommendation

<!--
  Purpose: replace fixed hardware profiles with a measured, math-backed Auto mode that tells an average volunteer
  which models to run and how; define one descriptor that lets every engine and the gateway talk about a model the
  same way. Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): node -> gateway capability reports (self-reported numbers, untrusted),
  the desktop app -> local Ollama / NEXUS (loopback only), descriptor files fetched from a gateway (signed).
  Status: brainstorm 2026-12-03, proposed ADR-040. Nothing here is built.
-->

## 1. What exists today

| Piece | What it does | Gap |
|---|---|---|
| `deploy/volunteer/setup.sh` hardware profiles | Five fixed profiles chosen by thresholds (`vram ≥ 16 → gpu-large`, `≥ 8 → gpu-small`, unified RAM 64/128) | `gpu-large` runs `qwen2.5-coder:7b` on a 24 GB card that could run a 32B. `OLLAMA_NUM_PARALLEL=2` everywhere. Nothing is measured. |
| Node `SelectModels` (`P2P-AI-Nodes/Go/internal/node/models.go`) | Largest catalog model within 90 % of the biggest GPU (or 50 % of RAM, max 14B on CPU), plus one ≤ 4B helper | Ignores bandwidth, so it cannot tell "fits" from "fits and is usable". No MoE entries. Context and KV are not counted. |
| Gateway `ModelVRAMGB`, `KVExtraGB` | Name-based size guess; one KV constant | Off by 0.63x to 4.9x per model ([01](01-runtime-math-and-throughput.md) RT-2) |
| `scripts/cpu_bench.py` | Times prefill, decode, prefix reuse and parallel load on a loopback Ollama | A developer tool, not wired into setup or the app |
| Gateway speed score | EWMA tok/s once a node has served; neutral before that | A new node's first requests are routed blind |
| NEXUS `auto_tune.rs` | Per-model probe, refine and exploit loop for training settings | The same pattern can be reused for inference settings |

## 2. Auto in one paragraph

The person clicks **Auto**. In about two minutes the app:

1. reads the hardware;
2. runs a short probe that measures this machine's real bandwidth factor `eta`;
3. predicts the token rate of every catalog model and format with the roofline model;
4. picks the best set of models, slots and context that fits, using the score in section 4;
5. confirms the top pick with one real run;
6. tunes one knob at a time by golden-section search.

It then shows a plain sentence, for example *"Recommended: qwen2.5:14b, about 25 words per second, 4 people at
once. Faster option: qwen2.5:7b. Smarter option: qwen2.5:32b (slow on this machine)"*, and publishes the measured
numbers to the gateway as a signed capability.

## 3. The phases

```mermaid
flowchart LR
  D[Detect<br/>GPU, VRAM, RAM, OS, engines] --> P[Probe ~20-60 s<br/>tiny model decode + prefill]
  P --> E[eta = measured / roofline]
  E --> R[Predict every catalog entry<br/>T = eta x roofline]
  R --> S[Score + pack<br/>section 4, 5]
  S --> C[Confirm top pick<br/>one real run, 60 s sustained]
  C --> T[Tune one knob at a time<br/>golden-section search]
  T --> A[Advertise signed capability<br/>measured tok/s, slots, kv_bytes_per_token]
  A --> G[Gateway: prior for speed score,<br/>recommendations for missing models]
```

* **Detect.** Reuse `setup.sh`'s `detect_vram_gb` and `detect_ram_gb`, and the desktop core's engine detection.
  Add the bandwidth class from a lookup table (calculations.md `DEVICES`), used only as the starting prior.
* **Probe.**
  * Use `llama3.2:1b`, which is already in the catalog and small enough to download quickly. Run 256 tokens of
    decode at 512 context, then a 2k prefill.
  * The ratio of measured to predicted decode rate is `eta`, which captures the driver, the engine build and
    thermal state.
  * Measure separately for each engine (Ollama, NEXUS proxy, NEXUS native) and each device.
* **Predict.** `T(m, f) = eta × bandwidth / (active_bytes(m, f) + ctx × kv_bytes_per_token(m))`, from
  calculations.md section 2. AlphaDev's lesson is the reason for this phase: estimate with a model, and measure
  only the few candidates that matter.
* **Confirm.** Run the top pick for 60 s sustained, so that thermal throttling shows. If the measured rate is more
  than 25 % below the prediction, recompute `eta` and re-rank.
* **Tune.** Golden-section search on one unimodal knob at a time: `num_parallel`, then `num_ctx`, then the split
  layer for two GPUs. That is 7 to 10 probes instead of 16 to 64 (calculations.md section 11).
  * When knobs interact, for example `num_parallel` × `num_ctx` × KV type on one memory budget, one knob at a time
    can miss the joint best setting. A small **Bayesian optimisation** loop is the option for that case: a Gaussian
    process over (knobs → sustained tok/s) with an expected-improvement pick, about 10 to 15 probes. It is optional
    and only for advanced users or the master's fleet-wide tuning; the default stays golden-section search.
* **Advertise.**
  * New optional capability fields: `bench: {engine, model_digest, decode_tps, prefill_tps, slots, eta, measured_at}`.
  * The gateway uses `decode_tps` as the **prior** for the speed score of a node with no record yet. Its own EWMA
    replaces the prior after a few requests.
  * Self-reported numbers never raise trust, and the gateway caps them at 2x its fastest measured node of that
    model (CWE-20, NIST SI-10).

## 4. The universal recommendation method

The same formula serves an average user ("which model?"), the node (`SelectModels`), the gateway ("which model
should this volunteer add?") and every engine.

**Constraints.** A candidate `(model m, format f, slots s, context c)` must satisfy:

```
weights(m, f) + s × c × kv_bytes_per_token(m, kv_type) + overhead  ≤  usable_memory
```

Here `usable_memory` is 0.9 × VRAM for a GPU, or 0.5 × RAM for CPU (today's `SelectModels` factors), and
`overhead` is 0.5 GB. A candidate must also pass the licence and parity gates.

**Speed.** `T = eta × roofline(m, f, c/2)`, using the mean context fill over an answer.

**Quality.** `Q = q(m) × (1 − penalty(f))`.

* `q(m)` comes from the network's own eval rounds (Autopilot evals, the NEXUS parity runs) and is stored in the
  descriptor (section 6).
* Format penalties: q8_0 0.5 %, Q4_K_M 3 %, Q4_0 5 %. A post-training-ternarized model gets 25 % until a measured
  value replaces it. A natively trained ternary model gets its own measured `q`.

**Utility for one use:**

```
U = Q × min(1, T / T_target)^α          α = 0.5 (diminishing returns on speed)
```

`T_target` depends on the use: 15 tok/s for chat (above reading speed), 30 for agent loops (many steps), and 5 for
overnight batch work.

**Result on five machines** (calculations.md section 5; the quality indices are placeholders, so the *method* is
what is shown, not the ranking):

| Machine | Auto #1 pick | Est. tok/s | Today's profile |
|---|---|---:|---|
| CPU laptop, 16 GB | qwen2.5:7b Q4_0 | 13 | qwen2.5-coder:7b |
| RTX 3060 12 GB | qwen2.5:14b Q4_K_M | 25 | qwen2.5-coder:7b |
| RX 7900 XT 20 GB | qwen2.5:14b q8_0 | 32 | qwen2.5-coder:7b |
| RTX 4090 24 GB | qwen2.5:32b Q4_K_M | 32 | qwen2.5-coder:7b |
| Mac 64 GB (M2 Max) | qwen3:30b-a3b q8_0 | 70 | qwen3-coder:30b |

**Explanations for average users.** The app shows the top pick, one faster and one smarter alternative, and why:
"fits with room for 4 people at once", "slower than reading speed on this machine". A technical drawer shows the
formula's terms (the gateway's `Explain` already shows score components the same way).

## 5. Packing several models into one machine (a knapsack)

A volunteer may host a chat model, a coder, an embedder and a small draft model. Choosing the set is a 0/1
knapsack:

```
maximise   Σ_i  w_use(i) × U_i          (w_use = the gateway's demand share for that model, or user preference)
subject to Σ_i  memory_i ≤ usable_memory, at most MaxLoaded models (HardMaxModel today)
```

* Solve it by dynamic programming over memory in 0.1 GB steps. 50 catalog entries × 3 formats × 200 steps is
  30,000 cells, under a millisecond.
* The node's current rule ("largest, plus one ≤ 4B helper") is a special case.
* With the gateway's demand weights (section 7), the solution also answers "what is most useful to the network?".

## 6. A universal model descriptor (UMD), not another weight format

The request was "a universal model format". Weight formats keep multiplying (GGUF, safetensors, NEXUS
`.nxm` / `.nexus`, MLX). What the network lacks is one **descriptor** that names a model the same way on every
engine and carries what scheduling needs. The weights stay in their native formats and are addressed by SHA-256
(ADR-005).

```json
{
  "umd": 1,
  "id": "sha256:<digest of the canonical descriptor>",
  "family": "qwen2.5",
  "name": "qwen2.5:14b",
  "arch": {"kind": "dense", "params_b": 14.7, "active_b": 14.7, "layers": 48, "attn_layers": 48,
           "kv_heads": 8, "head_dim": 128, "native_ctx": 32768},
  "weights": [
    {"format": "gguf", "quant": "Q4_K_M", "bpw": 4.85, "sha256": "<blob digest>", "bytes": 8988110976},
    {"format": "nxm", "quant": "ternary-2bit", "derived_from": "<gguf digest>", "sha256": "<digest>",
     "parity": {"status": "pending", "vectors": "nexus-parity-v1"}}
  ],
  "engines": {"ollama": "ok", "nexus-proxy": "ok", "nexus-native": "parity-pending", "cpp-stage": "ok"},
  "quality": {"source": "p2p-eval-2026-12", "index": 66, "per_task": {"code": 61, "chat": 70}},
  "licence": {"spdx": "Apache-2.0", "redistribution": true},
  "signature": {"by": "gateway-or-master key id", "ed25519": "<sig>"}
}
```

* **The KV fields** make RT-2 exact without the node having to ask Ollama.
* **`derived_from` with parity status** records that a NEXUS conversion is the same model only once the parity gate
  passes. Until then it is advertised as a separate model ([04](04-nexus-integration-and-engine-routing.md)).
* **Signed by the gateway or the master.** A node cannot invent quality numbers. It can only report measured
  speeds, which section 3 caps.
* **Canonical JSON.** Hash it with the same canonical JSON rules as the signed adverts (`P2PAD-V1`), so the
  NEXUS, IDE and TandemForge verifiers can share test vectors (ADR-038 Part E).

## 7. Network-level Auto: what should this volunteer host?

The gateway knows, per model, its queue wait, its `503 no_capacity` count and its demand rate λ. From Erlang C
(calculations.md section 9) it computes the slots each model needs for P(wait) ≤ 5 % and subtracts the slots that
are online. The models with the largest deficit get a high `w_use` in section 5. A volunteer who presses Auto then
sees *"The network is short of qwen2.5:14b; hosting it would help the most"*. This is advice only, and the
volunteer decides (ADR-022 spirit: proposals, not actions).

## 8. Security

| Threat | Control | Reference |
|---|---|---|
| A node inflates its benchmark to attract traffic | Prior only; capped at 2x the best measured node; replaced by gateway-measured EWMA; repeated gaps lower reputation | CWE-20, NIST SI-10 |
| A forged descriptor claims a licence or quality | Descriptors are signed by the gateway or master key; nodes only reference them by id | CWE-345, CWE-347 |
| The probe downloads a model from an untrusted source | Probe model by digest from the configured Ollama registry; `/api/pull` through the guard; digest checked | ADR-005 |
| The benchmark talks to a non-local service | Loopback only, as `cpu_bench.py` already enforces | CWE-918 |
| Auto picks a model the volunteer did not agree to download (size, licence) | Auto shows size and licence and asks before any pull | NIST CM-7 |

## 9. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | `eta` probe on the PC (RX 7900 XT, RX 580, CPU) with three engines | Predicted vs measured decode within ±20 % for 3 other models | Probe ≤ 60 s |
| 2 | Auto vs fixed profile on 3 volunteer machines | Auto's pick serves ≥ 1.5x the quality-weighted tokens per hour in a replayed trace | Same total memory |
| 3 | Knapsack packing vs the "largest + helper" rule | Higher demand-weighted utility in the replay; no out-of-memory | MaxLoaded cap |
| 4 | UMD v1 vectors in the Go node, the NEXUS proxy and the IDE | All three verify the same signed descriptor and refuse the tampered one | Strict parser |
