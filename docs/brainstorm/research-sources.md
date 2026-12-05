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

## Pass 6 sources (2026-12-03)

| Source | Takeaway | Used in |
|---|---|---|
| Microsoft Quantum: single-qubit gates, universal gate sets, multi-qubit gates, circuits (re-read in depth) | Pauli gates are 180° rotations; H maps `|0⟩` to the equator; S and T are phase gates; {H, S, T, CNOT} and {Toffoli, H} are universal; a Bell state is H then CNOT; measurement turns quantum wires into classical bits | [10](16-quantum-gates-tensor-networks-and-evolution.md) QG-1 to QG-7 |
| Wikipedia, *Evolutionary programming* | Fogel (1960s): finite-state machines evolved by mutation only; Gaussian, then Cauchy ("fast EP") and Lévy mutation; self-adaptive step sizes | [10](16-quantum-gates-tensor-networks-and-evolution.md) EVO-1, Brainstormed.md EV-5 |
| TurboQuant (Zandieh, Daliri, Hadian, Mirrokni; arXiv 2504.19874, ICLR 2026) | Random rotation, a Lloyd-Max scalar codebook and a 1-bit QJL residual; quality neutral at 3.5 bits per channel, small loss at 2.5; no calibration. LongBench on Llama-3.1-8B 50.06 = FP16; needle-in-a-haystack 0.997. Merged into vLLM (PR 38479) | [10](16-quantum-gates-tensor-networks-and-evolution.md) QG-1, calculations.md §14 |
| SpinQuant (Liu et al., arXiv 2405.16406) and QuaRot (Ashkboos et al.) | Rotations remove outliers before 4-bit quantization. Random rotations vary by up to 13 points, so learned ones help: LLaMA-3 70B W4A4KV4 averages 41.3 (QuaRot) vs 70.1 (SpinQuant). QuIP# also uses Hadamard incoherence | [10](16-quantum-gates-tensor-networks-and-evolution.md) QG-1 |
| CompactifAI (Tomut et al., arXiv 2401.14109) | MPO by sequential SVD truncated at bond dimension χ, plus a healing retrain: LlaMA-2 7B to 2.1B parameters, 93 % less memory with int4, 2–3 % accuracy drop (MMLU 46.41 → 44.16); deeper layers compress better | [10](16-quantum-gates-tensor-networks-and-evolution.md) QG-2, calculations.md §15 |
| Evolutionary Optimization of Model Merging Recipes (Akiba et al., Sakana AI; arXiv 2403.13187) | Evolution over parameter space (TIES/DARE with CMA-ES) and data-flow space (layer order); EvoLLM-JP 7B scores 52.0 on MGSM-JA where no source scores above 30.0; no gradient training | [10](16-quantum-gates-tensor-networks-and-evolution.md) EVO-2, EV-6 |
| SGLang RadixAttention (Zheng et al., arXiv 2312.07104); vLLM automatic prefix caching | A radix tree of cached prefixes with LRU eviction (up to 6.4x throughput on multi-call workloads); vLLM hashes 16-token blocks | [09](15-source-audit-hot-path.md) §6, [10](16-quantum-gates-tensor-networks-and-evolution.md) QG-5, ADR-050 |
| Johnson–Lindenstrauss lemma | Random projections preserve distances within 1 ± ε at `k = O(log n / ε²)`; 1-bit sketches keep unbiased inner products (QJL) | [10](16-quantum-gates-tensor-networks-and-evolution.md) section 10 |
| The P2P-AI source itself (commit e5e7b4e) | Line-level audit of `executor.go`, `node.go`, `ollama.go`, `config.go`, `node_attach.go`, `scheduler.go`, `server.go`, `options.go`; package and lock counts for the gateway | [09](15-source-audit-hot-path.md), [11](17-restructure-registry-snapshot-and-packages.md) |

Claims not used, because they could not be traced to a primary source: speed-up figures for TurboQuant on consumer
GPUs from secondary blogs, and Ollama or llama.cpp support for rotated KV.

## Pass 9 sources (2026-12-04)

| Source | What it says | Used in |
|---|---|---|
| DistServe (Zhong et al., OSDI 2024, arXiv 2401.09670) | Prefill and decode on separate GPUs, goodput under TTFT/TPOT SLOs: 7.4x more requests or 12.6x tighter SLO than vLLM; 2 prefill + 1 decode GPU gives 2.1x per GPU over colocated in its example; KV moves over fast interconnects | [13](19-serving-phases-energy-and-queues.md) §3, D45 |
| Splitwise (Patel et al., ISCA 2024, arXiv 2311.18677) | Prompt and token machine pools, KV over InfiniBand (layer-wise for prompts ≥ 512 tokens); 1.4x throughput at 20 % lower cost, or 2.35x at equal cost and power; token phase fits cheaper hardware | 13 §3, D44 |
| Sarathi-Serve (Agrawal et al., OSDI 2024, arXiv 2403.02310) | Chunked prefill with stall-free batching under a token budget; naive mixing raises time-between-tokens up to 28.3x; up to 2.6x (Mistral-7B, one A100) | 13 §4 (head-of-line context) |
| Lookahead decoding (Fu, Bailis, Stoica, Zhang; ICML 2024, arXiv 2402.02057); llama.cpp `--spec-type ngram-*` | Exact Jacobi-style decoding with n-gram verification, no draft model: up to 1.8x MT-Bench, 4x code with several GPUs; llama.cpp ships draftless n-gram modes | 13 §2 |
| "Speculative Decoding Speeds Tool Calls, Not Agent Loops" (Towards Data Science, 2026-11-27) | 29,854 timed requests, Qwen3-8B Q4_K_M + Qwen3-0.6B, llama.cpp build 11960: agent steps 77 % prefill, draft 0.94x uncached and 1.10x with cache; tool calls 1.41x, JSON 1.65x; Amdahl within 0.011; cache reuse 92.8 % (97.8 % after step 1); ngram-mod 1.00–1.03x; break-even acceptance 0.43 (0.60 with a 1B draft); k = 4 best for mixed traffic; Qwen3's template breaks the prefix match 4 tokens early | 13 §2, D43, calculations §18 |
| Ollama `docs/modelfile.mdx`, `api/types.go:722` (commit `e0e7301`, 2026-12-03) | `draft_num_predict`: separate drafts default to 4, embedded MTP heads need it set, 0 disables drafting | 13 §2, D43 |
| M. Horowitz, "Computing's Energy Problem", ISSCC 2014 | 45 nm: 32-bit add 0.1 pJ, FP32 multiply 3.7 pJ, 8 KB SRAM read 5 pJ, 32-bit DRAM read 640 pJ | 13 §6, calculations §22 |
| `state-spaces/mamba-2.8b-hf` `config.json` | 64 layers, hidden 2560, expand 2, state_size 16, conv_kernel 4: a fixed recurrent state | 13 §3, D46 |
| The P2P-AI source (branch at `fea64e6`) | `executor.go`, `executor_sender.go`, `ollama.go`, `nexus_backend.go`, `node.go` heartbeat loop, node `scheduler.go` queues, gateway `node_attach.go` `events()`, `server.go` `readBodyLimit`, `config.go` body-limit floor, `options.go` allow-list | 13 §1, §4, §8 |

Not used: secondary blog figures on Ollama MTP speed-ups (the Ollama source and docs were read instead).

## Pass 10 sources (2026-12-04)

| Source | What it says | Used in |
|---|---|---|
| `github/choosealicense.com` at `bec700d` (content CC BY 3.0, code MIT) | 47 license templates with SPDX ids and permission/condition/limitation tags (`_data/rules.yml`); "no license" means no permission (`no-permission.md`) | 14 §5.3, §6; license-matrix §5 |
| `licensee/licensee` (MIT) `lib/licensee.rb`, `content_helper/similarity_methods.rb` | `CONFIDENCE_THRESHOLD = 98`; Dice over word sets, plus bigram Dice against scrambling (issue #602) | 14 §6.1, D60 |
| Qwen2.5 model cards (raw front matter): 0.5B, 7B, 14B `apache-2.0`; 3B `qwen-research`; 72B `qwen`; Qwen2.5-Coder-3B `qwen-research`; Qwen3-8B `apache-2.0` | License varies by size inside one family | 14 §2, D53, L-F1 |
| Qwen Research License (Qwen2.5-3B-Instruct `LICENSE`) | §2.a non-commercial only; §3.c notice; §4.b "Built with Qwen" when outputs train a distributed model | 14 §2 |
| `meta-llama/llama-models` `models/llama3_2/LICENSE`, `USE_POLICY.md` | §1.b.i "Built with Llama" and a "Llama" name prefix for models trained on outputs; §1.b.iv use policy; §2 700 M MAU; multimodal rights not granted to EU-domiciled licensees | 14 §2 |
| Gemma Terms of Use (gemma.ai/resources/terms, modified 2026-04-01) | Hosted service = Distribution (1.1(b)); distillation from outputs = Model Derivative (1.1(e)); prohibited use policy (3.2); no rights claimed in outputs (3.3); Gemma 4 under Apache-2.0 | 14 §2 |
| Mistral AI Non-Production License `MNPL-0.1` (Codestral-22B card) | §3.2 non-production only, no hosted or managed service even free of charge; §4.2 no ownership of outputs | 14 §2, D56 |
| Model cards: microsoft/phi-4 (MIT), bigcode/starcoder2-15b (OpenRAIL-M; data filtered for permissive licenses; verbatim reproduction possible), jinaai/jina-embeddings-v3 (CC-BY-NC-4.0), DeepSeek-Coder-V2-Lite (deepseek-license) | Facts table rows; training-data provenance | 14 §2, §7 |
| Ollama `api/types.go:929–930` at `e0e7301` | `/api/show` returns `licenses []string`, one per license layer | 14 §3, §6.2 |
| The P2P-AI source (branch at `3a0bcdd`) | `models_catalog.go:92`, `api_models.go:382–385`, `server.go:2191`, `trust.go:114`, `config.go:243/348/351`, `node_attach.go` options map, `options.go:46`, `deploy/ollama-models.json`, web `seed.ts`, `db.ts:52` | 14 §3 |

