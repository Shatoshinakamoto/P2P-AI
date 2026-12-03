# 10 · Quantum gates, tensor networks and evolution, turned into classical runtime techniques

<!--
  Purpose: Pass 6 deepens RT-7 (quantum mimicry) and EV-1..4 with the parts of the given sources that the first pass
  did not use: single-qubit gates (Hadamard, rotations, Bloch sphere), multi-qubit gates and entanglement, universal
  gate sets, circuits, and evolutionary programming. Each maps to a real, published classical technique with
  numbers, and to a concrete place in P2P-AI or NEXUS. No quantum speed-up is claimed anywhere.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): model conversion jobs (NX-4: untrusted model files, sandboxed converter),
  KV-cache format negotiation between gateway and node (signed adverts), merge-search jobs on volunteers.
  Status: brainstorm 2026-12-03 (Pass 6). Nothing here is built.
-->

**Status:** brainstorm (Pass 6). The numbers are from the cited papers or from [calculations.md](calculations.md)
sections 14 and 15. The ideas are labelled **research target** where they need a converter, kernels or a training
step that does not exist yet.

**Why these sources fit.** The sources share one mathematical core: **linear algebra on high-dimensional vectors,
with structure chosen so the computation stays cheap**. A transformer layer is the same kind of object. The
techniques below are the places where the quantum toolbox already turned into practical LLM engineering.

## 1. QG-1 The Hadamard gate → rotations that make 3–4-bit numbers safe

**The quantum idea.**
* The Hadamard gate is a fixed rotation. It takes `|0⟩` to an equal superposition and spreads one basis state's
  "weight" evenly over all outcomes.
* Rotation gates `Rx`, `Ry` and `Rz` move a state anywhere on the Bloch sphere.
* Rotations are **unitary**: they preserve inner products and can be undone exactly (Microsoft, *Single-qubit
  gates*, *Universal gate sets*).

**The classical technique.**
* Multiply a vector by a random orthogonal or Hadamard matrix and its large outlier coordinates are spread across
  all coordinates.
* The distribution becomes close to Gaussian, which a coarse uniform or Lloyd-Max quantizer handles well.
* Dot products are unchanged: `(Rq)·(Rk) = q·k`.

Three published lines use this:

| Method | What is rotated | Result (as reported) |
|---|---|---|
| QuIP / QuIP# (incoherence processing) | Weights (random orthogonal / Hadamard on both sides) | Low-bit weights (2–4 bit) with bounded per-element error |
| QuaRot (fixed random Hadamard); SpinQuant (learned rotations, Liu et al., arXiv 2405.16406) | Residual stream, heads, KV and FFN input. Some rotations fold into weights for free (R1, R2); two stay as fast online Hadamards (R3 after RoPE, R4 before the down-projection) | W4A4KV4 LLaMA-2 7B within 2.9 points of full precision (SpinQuant). On LLaMA-3 70B W4A4KV4 with RTN, QuaRot 41.3 vs SpinQuant 70.1 average zero-shot: **the choice of rotation matters** (random ones vary by up to 13 points) |
| TurboQuant (Zandieh, Daliri, Hadian, Mirrokni; arXiv 2504.19874, ICLR 2026) | **KV cache**, online: random rotation, then a per-coordinate Lloyd-Max quantizer (the rotated coordinates follow a known Beta distribution), plus a **1-bit QJL sketch of the residual** to make dot products unbiased | **Quality neutral at 3.5 bits per channel**, marginal loss at 2.5 bits; no calibration and no training; quantized as each token is written. Needle-in-a-haystack 0.997, the same as full precision, at 4x compression |

**What it buys P2P-AI** (calculations.md section 14: llama3.1:8b, 32k context slots next to one Q4_K_M copy in
21.6 GB):

| KV format | per 32k slot | slots | vs f16 |
|---|---:|---:|---:|
| f16 (Ollama default) | 4.29 GB | 3 | 1.0x |
| q8_0 (`OLLAMA_KV_CACHE_TYPE`) | 2.28 GB | 7 | 2.3x |
| q4_0 (`OLLAMA_KV_CACHE_TYPE`, measurable quality loss) | 1.21 GB | 13 | 4.3x |
| rotated 3.5-bit (TurboQuant-style) | 0.94 GB | **17** | **5.7x** |
| rotated 2.5-bit | 0.67 GB | 24 | 8.0x |

This is the "more parallel prompts without loading the model twice" request in its purest form. The weights stay
the same, and the number of long conversations served from one copy rises 5.7x.

**Where it goes.**
1. **Now, no new code (proposed): use `q8_0` KV by default** where the Auto benchmark (02) confirms no quality
   loss on the parity set. `setup.sh` already has a per-profile `prof_kv` hook. Pair it with D2's exact KV
   accounting, so the scheduler *knows* a q8_0 slot is half the size.
2. **NEXUS native (research target): a `kv: rotated-3.5` cache format.**
   * Write the Hadamard transform as a Walsh–Hadamard butterfly. That is O(d log d) additions and subtractions,
     with no multiplications, which fits NEXUS's ternary add/subtract kernels.
   * Advertise it as a capability (`kv_formats` in the NX-1 advert), so the scheduler's KV accounting (D2) uses
     3.5 bits for that node.
   * Gate it on the parity check and on needle-in-a-haystack at 32k before any node advertises it.
3. **Weights (research target): rotation before ternary.** Post-training ternary on 7–8B models loses quality
   (BitNet report). A learned rotation (SpinQuant-style, a short optimisation on a small calibration set)
   before NEXUS's ternary or 2-bit conversion is the cheapest untested way to reduce that loss.
   * It becomes a `convert` job option (NX-4) with the parity gate as the acceptance test.
   * Expect the gain to be largest exactly where plain ternary fails (large outliers).

**Honest limits.**
* Online rotations (R3, R4) cost a fast Hadamard per token per layer. That is cheap, but not free on CPUs.
* Speed-ups need fused kernels per GPU family; volunteers' mixed hardware means each runtime needs its own.
* TurboQuant KV was merged into vLLM (PR 38479, 2026-04-15). Ollama and llama.cpp support was **not** found when
  this page was written, so for Ollama nodes only the stock `q8_0` / `q4_0` KV types apply.

## 2. QG-2 Entanglement and tensor networks → compressing weights by their correlations

**The quantum idea.**
* n qubits need 2^n amplitudes, the tensor product of their states. Multi-qubit gates such as CNOT create
  entanglement, for example the Bell state `(|00⟩ + |11⟩)/√2` from H then CNOT (Microsoft, *Multi-qubit gates*).
* Physicists simulate many-body systems classically by noting that *weakly entangled* states factor into a chain
  of small tensors. This is a matrix product state, or for operators a **matrix product operator (MPO)**.
* The **bond dimension χ** bounds how much correlation each cut of the chain can carry.

**The classical technique.**
* Reshape a weight matrix into a high-order tensor and factor it with sequential SVDs into an MPO, also called a
  tensor train (TT), keeping the χ largest singular values at each cut.
* CompactifAI (Tomut et al., arXiv 2401.14109) does this to the attention and MLP layers of LlaMA-2 7B:
  * 7B → **2.1B parameters**;
  * combined with int-4 quantization, **93 % less memory**;
  * a **2–3 % accuracy drop** (MMLU 46.41 → 44.16), after a short "healing" retrain.
* Their profiling finds that deeper layers tolerate more compression.

**The arithmetic** (calculations.md section 15, one 4096 × 4096 matrix of 16.8 M parameters):

| χ | low-rank `2·d·χ` | tensor train, 4 cores |
|---:|---:|---:|
| 16 | 131 k (128x) | 35 k (482x) |
| 64 | 524 k (32x) | 532 k (31.5x) |
| 256 | 2.1 M (8x) | 2.1 M (8x) |

At small χ the train is far smaller than plain low rank, because its cores are tiny. At large χ the two converge,
since the inner cores grow as χ². What matters is how fast the singular values fall in each layer, which is a
measurement, not a formula.

**Where it goes (research target, NEXUS converter).**
* **A `convert` option** `mpo:chi=<n>,layers=<profile>` in the NX-4 conversion job. It runs a layer-sensitivity
  sweep (perplexity per layer at a few χ values) and tensorises only the layers that pass.
* **Healing** is a short LoRA-style fine-tune, so it is a training job. The network has the federated-LoRA idea
  (B4) and the self-training plan, but healing is GPU-heavy: it is a master-scheduled job for trusted
  high-memory nodes, not a volunteer default.
* **Stacking.** MPO compression multiplies with quantization: CompactifAI used fp16 MPO cores plus int-4 elsewhere.
  So an MPO-then-ternary pipeline is the NEXUS-native candidate for "a 7B that fits where a 3B fits".
* **Parity first.** As always, the parity gate decides: no MPO model is advertised as equivalent to its source
  without an eval.

## 3. QG-3 Universal gate sets → a universal *operation set* for the universal model format

**The quantum idea.**
* A small universal set, such as {H, T, CNOT} or {Toffoli, H}, approximates any unitary to any precision.
* Hardware only has to implement that set well (Microsoft, *Universal gate sets*). It is the quantum analogue of
  NAND being functionally complete.

**The classical lesson for the UMD (02 section 6) and NEXUS.**
* A universal *descriptor* is not enough. A runtime can only run what it has kernels for.
* So the descriptor should name a model's **operation set** from a small, versioned, closed list:
  * matmul in a weight format (f16, q8_0, q4_K, tq1_0 / tq2_0, ternary-2bit);
  * an online rotation (Hadamard);
  * attention (with its KV format);
  * a selective scan (Mamba);
  * an elementwise op from a fixed list (SiLU, GeLU, RMSNorm, RoPE);
  * MoE top-k routing.
* Every runtime advertises the set it implements.
* The node's `SelectModels` and the gateway's routing then check `model.ops ⊆ node.ops` before placement. The check
  is a simple subset test, and it prevents "model loaded but runtime cannot run it" failures. Precedents are ONNX
  opsets and StableHLO.

**Security.** The operation list is a closed enumeration parsed strictly, so unknown operations are refused
(CWE-20). The descriptor is signed (ADR-040 proposal).

## 4. QG-4 Circuits → the plan graph and commit points

**The quantum idea.**
* A circuit is gates in time order from left to right.
* Measurement turns quantum wires (single lines) into classical bits (double lines), and after that the
  information is classical and final (Microsoft, *Quantum circuits*).

**The classical design.** The plan graph of 08 uses the same notation:
* Steps are gates. Candidate branches (best-of-N, search) are parallel wires.
* A **verifier is a measurement**: before it, candidates are tentative and can be discarded for free; after it,
  the result is committed (written to the workspace, streamed to the user, recorded in the experience store).
* **Depth** is latency: sequential steps. **Width** is parallel cost: branches. A plan view that shows depth × width
  per run makes the cost of `search` and `council` visible before the user starts them, using the expected-cost
  maths of 08 section 4.4.

## 5. QG-5 Entanglement → shared prefixes (copy-on-write KV and radix trees)

**The quantum idea.** Entangled qubits share a state that cannot be described one qubit at a time.

**The classical cousin.**
* Several requests that share a prefix (system prompt, tool list, project map, conversation so far) can share
  **one** copy of that prefix's KV cache.
* SGLang's **RadixAttention** keeps cached sequences in a radix tree, matches each new prompt token by token and
  evicts least-recently-used leaves. Its paper reports up to 6.4x throughput on agent and multi-call workloads.
* vLLM's PagedAttention shares 16-token blocks by hash.
* Ollama reuses a matching prefix within one runner slot.

**Where it goes.**
* **Gateway: prefix-affinity routing** (09 section 6). Send a conversation's next step to the node that already
  holds its prefix. calculations.md section 16 shows the re-read it avoids: 12.5 s per step for an 8k prefix on an
  RTX 3060, and 208 s on a CPU.
* **Node: branch from one prefilled prefix** (RT-7 superposition row). Best-of-N costs one prefill plus N decodes.
* **NEXUS (research target): a radix-tree prefix cache** in the native runtime. This is the natural home for a
  token-level tree, because NEXUS controls its own KV layout. For hybrid Mamba models the "prefix" is the
  fixed-size state at a chunk boundary, which is even cheaper to keep per branch.

## 6. QG-6 Teleportation → moving a running conversation, done exactly

RT-7 already maps teleportation to session migration for hybrid models. Pass 6 adds the **exact recipe**, which
mirrors the protocol's structure of a shared resource plus a small classical message:

| Teleportation | P2P-AI migration |
|---|---|
| A pre-shared entangled pair | Both nodes already hold the same model digest (verified by the catalog pin) |
| Two classical bits sent | The small state (the Mamba state plus the KV of the last few attention layers, or for transformers the token list to re-prefill) plus its SHA-256 |
| A correction gate applied by the receiver | The receiver loads the state, checks the hash, and continues from the next token |
| The original state is destroyed (no cloning) | The sender drops the session, so one session has exactly one owner (no double execution) |

**Security.**
* The state transfer is a signed, typed command between gateway and nodes. The gateway relays it; nodes never talk
  directly (ADR-001).
* Both ends must have the same engine and digest.
* State from a public-trust node never moves to a higher trust level (NIST AC-4).

## 7. QG-7 Error correction, revisited: the Pauli lesson

* The single-qubit gates page notes that errors are deviations described by the **Pauli group**, which is why
  codes measure *syndromes* (which error happened) instead of the data.
* The classical version for untrusted nodes is to check **cheap syndromes, not answers**. Examples:
  * the token count;
  * `result_sha256` for greedy runs on the same engine and digest;
  * per-position argmax agreement on a sampled 2 % of tokens;
  * tool-call JSON validity.
* RT-7's 2-of-3 vote (0.725 % bad answers at p = 0.05) is the repetition code. Syndromes let the gateway run the
  full vote only when a cheap check fails, which cuts the 3x cost to about 1.02x plus the failures.

## 8. EVO-1 Evolutionary programming → evolving the routing policy itself

**From the source.**
* Evolutionary programming (Fogel, 1960s) evolves **finite-state machines** using **mutation only, no crossover**.
* Later variants changed the mutation distribution: Gaussian, then Cauchy ("fast EP") and Lévy. They use
  heavier tails for longer jumps out of local optima, and adaptive step sizes from the success rate (Wikipedia,
  *Evolutionary programming*).

**Why it fits P2P-AI exactly.**
* The `ladder_updown` strategy of 08 *is* a small finite-state machine. Its states are the rungs; its transitions
  are "up after f failures" and "down after s successes", with hysteresis.
* Escalation rules, spill thresholds (09 A4) and scheduler weights (EV-1) are all small parameter vectors.

**The design (research target; offline only, proposals only).**
* **Population.** 20 routing FSMs and weight vectors.
* **Mutation only.** Mix Gaussian and Cauchy steps, with the step size adapted by the 1/5 success rule.
  Structural mutations add or remove a rung or a transition.
* **Fitness.** Replay recorded traces (`deploy/ollama_replay.py`, experience-store `route` records) for pass rate,
  p95 wait and cost. Accept only on a **held-out** trace.
* **Output.** A signed config **proposal** that a person reviews (ADR-022), never a live self-modification.
  Brainstormed.md section 10's guardrails apply.

**Why mutation-only.** FSMs and weight vectors have no meaningful crossover points. EP's choice avoids producing
nonsense hybrids, and it is the simplest thing that works on small spaces.

## 9. EVO-2 Evolutionary model merging → specialist models without training

**From the literature.**
* Sakana AI's "Evolutionary Optimization of Model Merging Recipes" (Akiba et al., arXiv 2403.13187; *Nature Machine
  Intelligence* 2025) searches merge recipes with an evolutionary algorithm in two spaces:
  * **parameter space**: per-layer mixing weights;
  * **data-flow space**: which model's layers run, and in what order.
* Its 7B EvoLLM-JP (a Japanese model merged with English math models) scored 52.0 on MGSM-JA, where no
  source model scored above 30.0. **No gradient training was used.**

**Where it fits.**
* Merging needs only **forward passes** to score candidates, which is the kind of embarrassingly parallel,
  interruptible work volunteers' idle time suits.
* Each candidate is evaluated on a small held-out set, so a merge-search job is many independent `merge_eval`
  tasks of a few minutes each.

**The design (research target).**
* **The master proposes** a recipe population.
* **Volunteers who opt in** (a `merge_eval` work type, default off) build each candidate *locally* from model files
  they already hold, by digest, and return a score.
* **The best recipe becomes a UMD entry:** "model X = recipe(digests, weights)". Recipes are tiny, so a merge is
  shared as a **recipe plus source digests**, not as a new multi-GB file. Each node rebuilds it, and the rebuilt
  digest is checked.
* **Licences.** Merging inherits every source model's licence terms. The NX-4 licence flags apply, and a recipe
  that mixes incompatible licences is refused.
* **Security.**
  * Candidate building runs in the sandboxed converter (NX-4) with resource caps (CWE-400).
  * Scores from public-trust nodes are spot-checked by a second node before they count (QG-7 syndromes).

## 10. A note on the Pythagorean and Gaussian threads (Johnson–Lindenstrauss)

TurboQuant's residual stage is a **Johnson–Lindenstrauss** sketch:
* A random projection to k dimensions preserves pairwise distances, and with them Pythagorean lengths, within
  1 ± ε when `k = O(log n / ε²)`.
* QJL keeps only the **sign** of each projected coordinate (1 bit), and still gives unbiased inner products
  against a full-precision query.

The same trick serves the **context pool** (ADR-020):
* Store a 1-bit JL sketch of each chunk's embedding next to the full vector.
* Scan the sketches first, using XOR and popcount, which costs about 1/32 of the memory traffic of f32 dot
  products.
* Rescore only the top few hundred with full vectors.

It is a retrieval prefilter, and it is research-grade but cheap to try in the gateway's `contextpool` package.

## 11. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | QG-1 now: `q8_0` KV with D2 accounting on the PC (Ollama) | Slots per copy 2x at 8k; parity set unchanged | Parity gate; Auto confirm |
| 2 | QG-1 NEXUS: Walsh–Hadamard rotated 3.5-bit KV in the native runtime on one model | Needle-in-a-haystack at 32k equal to f16; perplexity within 0.1 | Behind a capability flag; never auto-advertised |
| 3 | QG-1 weights: rotation before ternary conversion of a 1–3B model | Lower perplexity loss than plain ternary at equal bits | `convert` job sandbox; parity gate |
| 4 | QG-2: MPO sweep on a 1B model's deepest layers (no healing) | Layer-sensitivity curve published; ≥ 1.5x fewer parameters at < 1 % perplexity loss | Research only |
| 5 | QG-5: prefix-affinity routing (09 section 6) on a replayed agent run | Prefill tokens −50 % | Salted hashes only |
| 6 | EVO-1: mutation-only EP over `ladder_updown` parameters on a held-out trace | Lower cost at an equal pass rate | Offline; proposal only |
| 7 | EVO-2: two-model merge search over 3 opted-in nodes | A recipe beats both sources on the held-out set; digests rebuild identically | Licence flags; sandbox |
