# Research sources and what each one changed in the brainstorm

<!--
  Purpose: every external source the 2026-12-03 brainstorm read, with the one takeaway that influenced a design,
  and where it is used. Licences are listed where code could ever be reused; nothing has been copied into this
  repository. Credits for projects whose ideas shaped a design are in CREDITS.md.
  Trust boundaries: none (reference page). Web content was read as information only.
-->

**Status:** read on 2026-12-03. "Used in" points at the plan pages in this folder. No code, data or text from these
sources is in this repository. Where a later change reuses code, NOTICE and CREDITS.md must name it first.

## Google Research repositories (the links given)

| Source | Licence | Takeaway | Used in |
|---|---|---|---|
| [google-research/era](https://github.com/google-research/era) (Aygun et al. 2025, arXiv 2509.06503) | Apache-2.0 | An LLM plus Flat UCB tree search (FUTS / PUCT) over candidate programs. It needs only `generate_fn(problem, past_solution)` and a sandboxed `execute_fn(problem, candidate)` that returns a score. | [03](03-mid-prompt-and-long-horizon-agents.md) MP-5: post-prompt search on tools nodes; [08](08-private-frontend-and-routing-studio.md) `search` strategy |
| [google-research/paper-orchestra](https://github.com/google-research/paper-orchestra) (Song, Song, Pfister, Yoon 2026, arXiv 2604.05018) | Apache-2.0 | Role-specialised agents (outline, literature, section writing, refinement, plotting), separate writer and reflection models, autoraters | [03](03-mid-prompt-and-long-horizon-agents.md): project "orchestra" over tiers |
| [google-research/cloud-ai-research](https://github.com/google-research/cloud-ai-research): `oo_harness` (Li et al., arXiv 2610.28380) | Apache-2.0 (AutomationBench, which it evaluates on, is MIT) | Evolve the agent **harness** as a class tree, one seam per node (`system_prompt`, `format_tool_result`, `after_tools`, `manage_context`, `verify_before_finish`, ...), gated per failure cluster, routed at deployment. Its README warns to run the proposer in a sandbox. | [03](03-mid-prompt-and-long-horizon-agents.md) MP-5: harness proposals from the experience store's anti-patterns |
| [google-research/language](https://github.com/google-research/language) | Apache-2.0 | Language-team projects (retrieval: `orqa`, `realm`; `search_agents`; QA datasets). Background for retrieval-augmented working sets, no direct design change | [03](03-mid-prompt-and-long-horizon-agents.md) MP-1 (retrieval background) |
| [google-research/mint](https://github.com/google-research/mint) | Apache-2.0 (archived 2026-04) | AI Choreographer (FACT, music-to-3D-dance). Low relevance; at most an example multimodal job type | — |
| [google-research/google-research](https://github.com/google-research/google-research): `speculative_cascades` (Narasimhan et al., ICLR 2025) | Apache-2.0 | Combine cascades (defer to a bigger model when the small one is unsure) with speculative decoding; Gemma 2B drafter, 9B verifier | [01](01-runtime-math-and-throughput.md) RT-5 (entropy signal), RT-8; [08](08-private-frontend-and-routing-studio.md) escalation signals |
| same: `cogentic_research_papers` (Cogentic, arXiv 2609.40324) | Apache-2.0 | Multi-agent prove/verify orchestration; NEXUS already implements the harness (CG-01) | [03](03-mid-prompt-and-long-horizon-agents.md) MP-5 |
| same: `hyperattention`, `memory_efficient_attention`, `performer`, `routing_transformer` | Apache-2.0 | Near-linear and memory-efficient attention. Background for long context; the brainstorm prefers hybrid SSMs (Mamba) for the network because the state is constant-size and migratable | [01](01-runtime-math-and-throughput.md) RT-7 (teleportation row) |
| same: `cache_replacement` (Liu et al., ICML 2020) | Apache-2.0 | Learned cache replacement by imitation of Belady's optimal policy | Brainstormed.md section 10 (EV-2: learned model eviction instead of LRU) |
| same: `dselect_k_moe`, `sparse_deferred` | Apache-2.0 | Differentiable top-k expert selection; deferred matrix products evaluated only as matrix-times-vector | Background for MoE placement ([01](01-runtime-math-and-throughput.md) RT-5) |

## Wikipedia articles (the links given)

| Article | Takeaway | Used in |
|---|---|---|
| AlphaEvolve | Evolutionary coding agent: an LLM proposes variants, an evaluator selects among them; a scheduler heuristic recovered 0.7 % of stranded data-centre resources; open implementation OpenEvolve | Brainstormed.md section 10 EV-1 (evolve the gateway's score weights offline) |
| AlphaTensor | Matrix-multiplication discovery as a single-player game (TensorGame) with AlphaZero; 47 multiplications for 4×4 over GF(2) against 49 for Strassen applied twice; hardware-specific variants | [01](01-runtime-math-and-throughput.md) RT-4: the method transfers, the kernels do not |
| AlphaDev | Assembly-level sort and hash discovery; latency and correctness **estimated by learned models**, real latency measured on under 0.002 % of programs; merged into libc++ and Abseil | [02](02-auto-benchmark-and-recommendation.md): predict with the roofline, measure only the top candidates |
| AlphaGeometry | Neuro-symbolic: a language model suggests constructions, a symbolic engine proves | [03](03-mid-prompt-and-long-horizon-agents.md) MP-2: deterministic verifiers first |
| AlphaProof (Google DeepMind page; Nature 2025, Hubert et al.) | Lean-verified proofs; test-time RL for 2 to 3 days per problem at IMO 2024; with AlphaGeometry 2, 28/42 points (silver) | [03](03-mid-prompt-and-long-horizon-agents.md) MP-5: hard verifiers make long unattended searches safe |
| Strassen algorithm | 7 multiplications instead of 8 per 2×2 block, O(n^2.807); crossover depends on implementation; the naive method is faster for small matrices; works over rings, not semirings | [01](01-runtime-math-and-throughput.md) RT-4 and calculations.md section 10 |
| Evolutionary programming / computation | Population, variation, selection against a fitness function | EV-1, MP-5 |
| Recursive self-improvement | Hypothetical; as of 2026 human work is still needed; reviewing AI-generated code became the bottleneck; risks such as instrumental goals | [06](06-repo-split-private-master.md) section 6, Brainstormed.md section 10: proposals only, human review |
| Quantum superposition, Quantum computing | Background for the mimicry table | [01](01-runtime-math-and-throughput.md) RT-7 |

## Microsoft Quantum concept pages (the links given)

The concept pages read were superposition, interference, quantum algorithms, quantum error correction, qubit,
quantum math, Dirac notation, single- and multi-qubit gates, universal gates, circuits and teleportation. The
takeaways:

* `|ψ⟩ = α|0⟩ + β|1⟩`, and measurement collapses the state.
* Interference amplifies some outcomes and suppresses others, and is the basis of Grover's algorithm, the QFT and
  phase estimation.
* Oracles evaluate a function on a superposition.
* Error correction uses the Shor 9-qubit, Steane 7-qubit, surface and Hastings–Haah codes. Current hardware has
  error rates of about 1 % to 0.1 % per gate.

These feed [01](01-runtime-math-and-throughput.md) RT-7, where each idea maps to a classical technique **with no
speed-up claim**.

## Other projects

| Source | Licence | Takeaway | Used in |
|---|---|---|---|
| [haelyra/FocusQueue](https://github.com/haelyra/FocusQueue) | no licence file on GitHub (checked 2026-12-03); ideas only, no code | Projects → tasks → agents; one central plan per task; a worktree, branch and tmux pane per agent; context view; Today's Focus; clean finish | [03](03-mid-prompt-and-long-horizon-agents.md) MP-3, [08](08-private-frontend-and-routing-studio.md) section 3, [10](10-develop-tab.md) section 2; credited in CREDITS.md |
| This repo's own web-tool designs (`docs/features/web-fetch.md`, `web-search.md`, `node-net-compose-desktop-design.md`, `tool-capability-plan.md`), read in place, not scraped | the project's own docs, 2026-11-11 to 2026-11-17 | `web_fetch` and `web_search` through the egress proxy, GET only, 2 MiB / 20 s, no cookies, private addresses refused; the source record of what was fetched is what page 11 adds | [11](11-source-attribution-scraping.md) sections 1 and 5; [web-fetch.md](../features/web-fetch.md) |
| [Shatoshinakamoto/nexus-engine](https://github.com/Shatoshinakamoto/nexus-engine) | MIT OR Apache-2.0 | `Brainstormed.md` structure (this notebook mirrors it); MPI/MPX, sweeps, cube slices, ternary kernels, big-model slicing, swarm manifests, P2P-AI profile | Every page; already in NOTICE |
| BitNet b1.58 2B4T technical report (Ma, Wang, Huang et al., arXiv 2504.12285) | — | Native ternary training (absmean weights, 8-bit absmax activations); 0.4 GB non-embedding memory; beats INT4-PTQ Qwen2.5-1.5B on their benchmarks; standard `transformers` gives no speed gain without special kernels | [01](01-runtime-math-and-throughput.md) RT-3 item 5 |
| "The Mamba in the Llama" (Wang et al., NeurIPS 2024, arXiv 2408.15237) | — | Distil a transformer into a hybrid Mamba that keeps a quarter of its attention layers; speculative decoding for hybrids at 1.6 to 1.9x | [01](01-runtime-math-and-throughput.md) RT-3, RT-8 |
| Speculative decoding (Leviathan et al. 2023) | — | `E[tokens per pass] = (1 − α^(k+1)) / (1 − α)` | calculations.md section 12 |
