# 14 · License-aware routing: a project's license decides which models may see its work

<!--
  Purpose: Pass 10 of the brainstorm. The user asked for requests that carry the project's license and a
  checkbox multi-select of acceptable model licenses (like an effort selector), automatic license detection, and
  routing that never sends work to a model whose license conflicts. This page works out what a "conflict" really is
  for model weights (four layers, not one), grounds it in the gateway source, and plans it in five phases.
  New decision rows D45 to D55 in Brainstormed.md. Numbers come from docs/brainstorm/license-matrix.md, which
  scripts/license_policy.py generates (25 unit tests, mutation-checked).
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (all proposed): a new request policy (client text, allow-listed, narrow-only), license
  facts in the model catalog (operator-reviewed, pinned to the digest), license text from the gateway's own Ollama
  (untrusted text, classified with bounds), and node-reported licenses (untrusted; may only narrow, never widen).
  Status: the reference rules, golden tables and detection are BUILT as a script with tests. The gateway, API and
  UI parts are PROPOSED (ADR-054). NOT LEGAL ADVICE: the page records what license texts say, with links.
-->

**Status:** Pass 10, 2026-12-04. §4 to §7 are built as `scripts/license_policy.py` and tested. The gateway, API
and UI (§5, §9) are proposals. The labels follow
[Brainstormed.md § Evidence labels](Brainstormed.md#evidence-labels). **This is not legal advice.** The network
enforces a policy the user or operator chose, and records which license produced each answer.

## 1. The idea, and the short answer

A developer opens a project, and the network sees `LICENSE` (Apache-2.0, say). The project settings then show a row of
checkboxes, next to the temperature slider:

```
Model licenses this project accepts        (detected project license: Apache-2.0 ✓, commercial ✓)
 [x] Permissive weights (Apache-2.0, MIT, BSD)
 [x] Copyleft weights (GPL, MPL family)
 [x] Open weights with a use policy (Llama, Gemma 1–3, OpenRAIL)
 [ ] Research / non-commercial only (Qwen Research, MNPL, CC-BY-NC)      ← off: the project is commercial
 [ ] Unknown or unreviewed                                                ← off: fail closed
 [ ] I will train or distill a model on the outputs
 [ ] Only weights without use restrictions ("strict open")
 Usable now: 81 % of the network's models
```

Every request from that project carries the policy, and the gateway routes it only to models that pass. A model that
fails is refused with a clear reason, or, under `auto` and tiered routing, skipped. No stage of the job (draft, final,
summary, embedding) reaches a refused model.

The short answer to "does it conflict with my project's license?" is that, for model weights, **the project license
is rarely the thing that conflicts.** The conflicts that are real and clear in the license texts come from **how the
work is used** and **who serves the model**. The design therefore asks three cheap questions that the project license
alone cannot answer, and pre-fills them from it:
- Is this commercial?
- Will outputs train a model?
- Do you want strict-open weights only?

## 2. What a "conflict" is for model weights: four layers

I read the licenses of the models this repository names most often (grep counts below) and three stricter examples.
Every sentence in this table comes from the linked text.

| Layer | Who it binds | What the text says (examples) | Enforcement |
|---|---|---|---|
| **L0 Serving** | The **node operator**, whatever the requester wants | MNPL-0.1 §3.2: you shall not supply the model "through a hosted or managed service … free of charge". Gemma Terms §1.1(b): a hosted service via API *is* Distribution, so the terms must be passed on | `NO_HOST` models are never served on a shared network. `HOST_IS_DIST` models get a license receipt (§5.4) |
| **L1 Use, hard** | The **requester** | Qwen Research §2.a: "FOR NON-COMMERCIAL PURPOSES ONLY". CC-BY-NC-4.0. Gemma §1.1(e): a model trained by distillation on Gemma outputs is a "Model Derivative". Llama 3.2 use policy: no multimodal rights for EU-domiciled licensees | Refuse the model when the policy says commercial (`NC`), or "I will train on outputs" (`DISTILL`) |
| **L2 Obligations** | The requester, later | Llama 3.2 §1.b.i: "Built with Llama", and a model trained on outputs must start its name with "Llama". Qwen Research §4.b: "Built with Qwen" / "Improved using Qwen" | **Never a block.** Reported in every answer (`ATTRIB`, `NAMING`) and stored with the job |
| **L3 Preferences** | The project's values | Use policies (`AUP`), field-of-use rules (OpenRAIL-M `FIELD`), user caps (`MAU`: Llama 700 M) | Off by default. One "strict open" checkbox refuses all of them |

**Where the project license really enters.**
- **Defaults.** Every OSI license lets anyone use the project commercially, so "commercial" starts ticked (fail
  closed).
- **A suggestion.** For copyleft licenses (GPL, AGPL, MPL), the UI *suggests* strict-open.
- **Not as a block.** None of the reviewed model licenses claims rights in outputs: Gemma §3.3 and MNPL §4.2 say so
  directly, and Llama and Qwen restrict only training other models on outputs. So a Llama answer pasted into a GPL
  project is not a license clash, and making strict-open a default would be wrong. §8 shows the cost: on the
  reference table it would halve the usable models.
- **The one honest project-license risk: verbatim recall.** A model can reproduce training code under a license
  that the project's license cannot absorb. The StarCoder2 card warns that the model "can generate source code
  verbatim from the dataset", while noting its training data was "filtered for permissive licenses". That is a
  property of the *model's training data*, so it gets its own field (§7).

**The same-family trap.**
- Qwen2.5 0.5B, 7B and 14B are Apache-2.0.
- Qwen2.5 **3B** and Qwen2.5-Coder **3B** are Qwen Research, which is non-commercial.
- Qwen2.5 72B is under the "qwen" license.

All three were read from the model cards' front matter. Gemma 1–3 use the Gemma Terms, while Gemma 4 is Apache-2.0.
**License is a property of the exact model tag and digest, not of the family.** That is why it belongs next to the
digest in the catalog.

## 3. Grounding in the source (audit)

| Finding | Where | Consequence |
|---|---|---|
| The catalog has **no license field**: `name`, `digest`, `vram_gb`, `auto_provision` | `models_catalog.go:92` (`CatalogModel`) | The license must be added here, pinned to the digest (CWE-494 already governs this file) |
| `/api/show` deliberately drops `license` (and `modelfile`) from the passthrough | `api_models.go:382–385` (`showFields`) | Right for clients (size, CWE-200). The gateway may still *read* it internally to classify |
| Ollama returns `licenses []string`, one entry per license layer | ollama `api/types.go:929–930` (`e0e7301`) | Auto-detection of a model's license is possible from the gateway's own Ollama (§6.2) |
| Every routing stage is planned from lists that are already filtered by trust, then requirements, tool safety and federation | `server.go:2191` `plan()`; `trust.go` header | License fits as the same kind of gate: once per model, before node ranking |
| **Side models** read user content with a model the user did not pick: summaries, embeddings and autopilot assist | `config.go:243, 348, 351` | They must pass the same check, or be skipped for that request. Otherwise work reaches a refused model silently |
| The shipped candidate list puts `qwen2.5:3b` (general) and `qwen2.5-coder:3b` (coder) on a public network, and the web seed lists `qwen2.5:3b` as an "edge" model | `deploy/ollama-models.json`; `P2P-AI-Web/TypeScript/src/lib/seed.ts:17` | **Finding L-F1:** both are non-commercial. Annotate them, or swap in `qwen2.5:1.5b`/`0.5b`/`qwen2.5-coder:1.5b` (Apache-2.0 by the family rule, re-check) for commercial networks |
| Projects store `default_model`, `temperature`, `max_output_tokens`, with **no license** | `P2P-AI-Web/TypeScript/src/lib/db.ts:52`; `app/app/projects/page.tsx` | The checkbox block belongs in this form, next to the temperature slider |
| `X-P2P-Trust` already shows the pattern: the key sets a floor, and a header may only *raise* it; anything else is an exact allow-list or 400 | `trust.go:114` `requiredTrust` | The license policy copies it: key policy ∩ project policy ∩ request, narrow-only |
| `scripts/licence_review.py` already checks the licenses of the project's own **dependencies** (R-017, `docs/files/licence-policy.md`), with the same SPDX semantics (`OR` better, `AND` worse) and regex fingerprints | `scripts/licence_review.py:215` | A different question (what this repository ships, not what a request may reach), but the same expression rules. The new script keeps them identical |
| This repository: `LICENSE` is Apache-2.0 after a 4-line preamble | detected 99.0 vs ECL-2.0 at 94.4 (license-matrix §6) | Detection survives a project preamble |

## 4. The model: bits, groups and one AND (built: `scripts/license_policy.py`)

**Restriction bits.** Each model license becomes an 11-bit mask of facts:

```
NC, NO_HOST, HOST_IS_DIST, AUP, ATTRIB, NAMING, DISTILL, MAU, GEO, FIELD, UNKNOWN
```

**The forbidden mask.** A policy turns into a forbidden mask:

```
forbidden = NO_HOST | UNKNOWN                         (always, on a shared network; UNKNOWN unless ticked)
          | NC                 if commercial
          | DISTILL            if training on outputs
          | AUP|FIELD|MAU|GEO|HOST_IS_DIST   if strict open
allowed(model) ⇔ group(model) ∈ ticked  ∧  (bits(model) & forbidden & ~(ATTRIB|NAMING)) = 0
```

**Why bits instead of a compatibility table.**
- A pairwise table of project licenses × model licenses grows as N × M and needs a lawyer for every new cell.
- Bits grow by one row per model, and the check is one AND: O(1) per model, done once per request because a
  catalog model has one digest and one license. 2¹¹ = 2048 possible masks cover every combination.
- The facts come from the text. The policy comes from the user. The two never mix.

**Multi-stage jobs.**
- A tiered draft, a summary or an embedding is a stage.
- Restrictions form a lattice under bitwise OR. The job's mask is the **join** (OR) of its stages, so the job passes
  if and only if every stage passes.
- Its obligations are the union over the stages.

From [license-matrix.md §3](license-matrix.md):

| Stages, MIT commercial | Verdict |
|---|---|
| `qwen2.5:3b → qwen2.5:7b` | **refused**: the draft stage is non-commercial |
| `qwen2.5:0.5b → qwen2.5:7b` | allowed |
| `llama3.2:1b → llama3.1:8b` | allowed; obligations `ATTRIB,NAMING` are passed on |
| `qwen2.5:7b → jina-embeddings-v3` | **refused**: the embedding stage is CC-BY-NC |

**Project defaults from an SPDX expression.**
- `AND` means the project must meet both licenses, so the stricter default wins.
- `OR` means the recipient may pick either, so the looser default wins: `MIT OR GPL-3.0` gets no strict-open
  suggestion, while `MIT AND GPL-3.0` gets one.
- The parser is bounded (256 characters, 32 tokens) and refuses anything else (`SPDXError`).

**Golden table.** The full presets × models matrix is in [license-matrix.md §2](license-matrix.md). The Go port must
give identical verdicts.

## 5. Requests, answers and the checkbox UI (proposed)

### 5.1 Where the policy comes from (narrow-only)

```
effective = key policy (admin, per API key)  ∩  project policy (stored)  ∩  request (header/body)
```

Each level can only remove groups or add forbidden bits, never the reverse. The rule is the same as `X-P2P-Trust`
(`trust.go`): an API key limited to permissive weights cannot be widened by a header (CWE-639, NIST AC-4).

### 5.2 Wire format

- **Headers, for simple clients** (exact allow-list, otherwise 400 `invalid_request`):
  - `X-P2P-Project-License: Apache-2.0` (an SPDX expression, parsed by the bounded grammar);
  - `X-P2P-Accept-Licenses: permissive,open-weights-policy` (groups);
  - `X-P2P-License-Use: commercial,train` (flags).
- **Body, for OpenAI/Ollama-shaped requests:** a `p2p.license` object with the same fields. It is removed before the
  request is forwarded to a node, in the same place `optionKeys` already filters (`options.go`).
- **Errors:**
  - A requested model that fails gets **403 `license_conflict`**. The message carries only allow-listed text: the
    group and bit names, never echoed client text (CWE-117/79). There is no retry header, because it is a policy
    decision, not load.
  - Under `auto` model choice or tiered drafting, failing models are skipped and listed in the routing explain
    record.

### 5.3 The UI (web project form, desktop, IDE)

- The block sits next to the temperature slider in `app/app/projects/page.tsx`. It is the same pattern as an effort
  selector: one per-project setting that every chat inherits, with a per-chat override that can only narrow.
- **License choice follows choosealicense.com's three doors** (the user's screenshot):
  - "simple and permissive" → MIT;
  - "care about sharing improvements" → GPL-3.0;
  - "my project isn't software" → CC-BY-4.0 or CC-BY-SA-4.0;
  - "don't want to choose" → *no license*, which is all rights reserved (choosealicense.com/no-permission). The
    policy is then the fail-closed default (commercial, no unknown models).
  - "More choices" opens the full list.
- **A "usable now" figure** under the boxes shows the share of online capacity the selection can reach (§8). The user
  sees the cost of a strict choice *before* the queue does.

### 5.4 License receipts (automatic compliance)

- Every answer carries `X-P2P-Model-License: <SPDX or LicenseRef>` and, when non-empty,
  `X-P2P-License-Obligations: ATTRIB,NAMING`.
- The job record keeps the license id with the catalog digest, so a project can later list which outputs came from
  Llama, for example before it trains on them (Llama §1.b.i naming).
- `HOST_IS_DIST` models (Gemma 1–3) meet their pass-the-terms duty the same way: the receipt names the terms. The
  gateway serves a short notice at `GET /v1/licenses/{id}` (a static, reviewed text).

## 6. Auto-detection (built for projects; proposed for models)

### 6.1 The project's license: runs on the client, sends only the SPDX id

**Signals,** in the order they are trusted:
1. `package.json`, `Cargo.toml` and `pyproject.toml` declarations (the author's own SPDX statement);
2. `SPDX-License-Identifier:` headers;
3. LICENSE/COPYING text.

**Matching the text.**
- Phrase rules give a quick probable answer.
- With templates, the text is scored against all 47 choosealicense.com templates. The score is the **lower of
  word-set Dice and bigram Dice**: Sørensen–Dice is `200·|A∩B| / (|A|+|B|)`, as in licensee, which GitHub uses.
- The name is accepted only if the score is **≥ 98 and at least 2 points above the runner-up**.
- When the signals disagree, or nothing is found, the user is asked. Meanwhile the fail-closed policy applies.

**Measured** on choosealicense.com `bec700d`, [license-matrix.md §5](license-matrix.md):

| Fact | Number | So what |
|---|---|---|
| Self-test, each template against all 47 | **45/47 named correctly, 0 wrong**, 2 handed back | Detection names nearly every common license and never guesses |
| AFL-3.0 vs OSL-3.0 | word set 99.0, bigrams 98.3 | Inseparable at 98 %, so the margin rule asks the user (correct: they differ in a few words) |
| CC-BY-4.0 vs CC-BY-SA-4.0 | word set **98.5**, bigrams **96.5** | **Word sets alone would confuse attribution with share-alike.** Bigrams separate them, which is why the score takes the lower of the two |
| A sorted word salad of the MIT text | word set > 98, rejected by bigrams | Resists the scrambling attack (licensee issue #602) |
| This repository's `LICENSE` (preamble + Apache-2.0) | 99.0 vs 94.4 | Survives a project's own header |

**Privacy.** The LICENSE text never leaves the machine. Only the SPDX id goes to the gateway (data minimisation, NIST
PT-2/PT-3). The reader is bounded:
- top-level files only, with fixed names;
- symlinks refused (CWE-59/22);
- 256 KiB per file (CWE-400);
- no backtracking regular expressions (CWE-1333).

### 6.2 A model's license: at the gateway, from its own Ollama, never from the node

- For uncatalogued models, the gateway asks **its own** Ollama `/api/show` for the `licenses` layers and classifies
  them. It needs a separate template set of model licenses, because the Llama 3.2 license scores only **20.1**
  against the closest OSS template, Apache-2.0.
- Unmatched text is `UNKNOWN`, refused by default.
- A node's advertised license is **untrusted** (CWE-807, the same rule as trust levels). It may only narrow: if a node
  says "non-commercial" for a model the catalog lists as Apache-2.0, that node is skipped for commercial requests and
  the operator is alerted. It can never turn an unknown model into a permissive one.

## 7. Training-data provenance and verbatim recall (research target)

This is where the *project* license does matter: an MIT project that receives a GPL function verbatim has a real
problem. The proposed mitigations come in order of cost:
- **A `training_data` field** in the catalog: `permissive-filtered`, `mixed` or `unknown`. StarCoder2 is the reviewed
  example of `permissive-filtered`. A project may prefer such models for code generation. This is a preference, never
  a block.
- **An optional output check:** long generated code spans could be hashed and compared with a public index. That is
  the idea behind StarCoder's search index and the duplicate filters some IDE assistants use. It is a research
  target: it needs an index, a threshold and a measured false-positive rate before any design.

## 8. What a narrower policy costs (queueing)

- **Fixed model:** when a request names one model, the license check is binary. The model either passes, and keeps
  its whole pool, or fails with a 403.
- **Choice of models:** under `auto`, tiered drafting and side models, a policy that admits a share `s` of the capacity
  squeezes the same load onto less hardware: `ρ' = ρ / s`.
- **The M/M/1 delay model:** mean wait / service = `ρ' / (1 − ρ')`.

With equal capacity per model (a stated toy assumption; the live share would come from adverts, see D41):

| Policy | Usable share | Wait/service at ρ 0.5 | at ρ 0.7 |
|---|---|---|---|
| No filter | 100 % | 1.00 | 2.33 |
| MIT / Apache / GPL default (commercial) | 81 % | 1.62 | 6.39 |
| MIT, training on outputs | 76 % | 1.91 | 11.31 |
| Research, non-commercial | 95 % | 1.11 | 2.77 |
| GPL with strict-open ticked | 43 % | **unstable** | **unstable** |

**Why it matters.**
- Strict-open on this fleet pushes ρ' past 1. The gateway must refuse (503) rather than queue without bound (CWE-400).
  The "usable now" figure warns the user first.
- This number is why strict-open is a suggestion, not a default.
- The filter itself costs one AND per model per request. Next to a `plan()` that ranks nodes, it is nothing.

## 9. Security controls (for the proposed gateway code)

| Risk | Control |
|---|---|
| A node lies about its model's license to attract work | License facts come from the operator-reviewed catalog, pinned to the digest (CWE-494). A node's claim may only narrow (CWE-807) |
| A header widens the key's policy | Narrow-only intersection, as with `X-P2P-Trust` (CWE-639, NIST AC-4) |
| Malformed or huge policy strings | Exact group allow-list; bounded SPDX grammar (256 chars, 32 tokens); 400 on anything else (CWE-20, CWE-674) |
| A refused model is reached through a side path | Side models (summary, embed, assist), tiered drafts, failover re-plans and federation members all use the same filtered lists, like trust (NIST AC-4) |
| Unknown model treated as permissive | `UNKNOWN` is forbidden unless explicitly ticked (fail closed, CWE-636, NIST SC-24) |
| Classifying a huge or hostile license layer | 256 KiB cap, linear scan, no backtracking regex (CWE-400, CWE-1333) |
| The project's code or LICENSE leaks to the network | Only the SPDX id is sent (data minimisation). The prompt itself is still governed by trust levels, and a proprietary project should also set `X-P2P-Trust: trusted` (suggested in the UI) |
| Error text echoes client input | Messages are built only from allow-listed group and bit names (CWE-117/79) |

## 10. Plan (phases, each with its acceptance test)

| Phase | Work | Accept when |
|---|---|---|
| **P0** (this pass, built) | `scripts/license_policy.py`, golden `license-matrix.md`, 25 tests, this page, ADR-054 | Tests pass; mutation check kills 5/5 mutants; 45/47 detection with 0 wrong |
| **P1** catalog | `license`, `license_bits`, `training_data` in `CatalogModel`, filled from a reviewed `deploy/model-licenses.json`. `NO_HOST` models refused at load on gateways that accept public or trusted nodes. Receipt headers on every answer | Go table test reproduces license-matrix §2 cell for cell; the L-F1 models are annotated |
| **P2** request policy | Headers and `p2p.license` body; per-key policy (admin); 403 `license_conflict`; side models, tiered drafts, `auto` and failover filtered | A refused draft or embedding stage is never contacted (fake-node test); a header cannot widen a key policy |
| **P3** UI | Web project form block, desktop/IDE detection (§6.1), "usable now" figure from gateway counts | Detection matches the script on fixtures; only the SPDX id leaves the client (request log check) |
| **P4** model detection | Gateway classifies its own Ollama license layers with a model-license template set; node adverts may narrow | Llama, Gemma, Qwen Research and MNPL texts classified; an unmatched layer stays `UNKNOWN` |
| **P5** research | Training-data provenance and an output snippet check (§7) | A false-positive rate measured on a labelled set before any design |

## 11. Decision rows (D45–D55)

| Id | Decision | Label |
|---|---|---|
| D45 | License is a property of the **digest**, stored in the catalog with restriction bits; never of a family name | proposed (P1) |
| D46 | **Four layers** (serving, use, obligations, preferences); only L0/L1 block, L2 is reported, L3 is opt-in | **built** in the reference script |
| D47 | **Bits + one AND** instead of a license × license table; a job passes only if every stage passes (lattice join) | **built** in the reference script |
| D48 | `NO_HOST` models never serve on a shared network, whatever the request | proposed (P1) |
| D49 | Policy is **narrow-only**: key ∩ project ∩ request, as with `X-P2P-Trust`; 403 `license_conflict` | proposed (P2) |
| D50 | **Side models and tiered drafts obey the policy**, or are skipped | proposed (P2) |
| D51 | **License receipts** on every answer and in the job record | proposed (P1) |
| D52 | **Client-side project detection**: manifests, SPDX headers, then text scored by min(word-set, bigram) Dice, ≥ 98 with a 2-point margin; disagreement goes to the user; only the SPDX id is sent | **built** (script); proposed in clients (P3) |
| D53 | Copyleft projects get a strict-open **suggestion**, never a default (it halves usable capacity on the reference table) | **built** (defaults) |
| D54 | The **"usable now" share** sits under the checkboxes; above ρ' = 1 the gateway refuses instead of queueing | proposed (P3) |
| D55 | (Pass 9 leftover, A10) Forward `top_p`, `top_k`, `seed`, `stop` to attached nodes. The gateway accepts them (`options.go`) but `node_attach.go` maps only `max_tokens`, `temperature` and `context_tokens`, and NODE-SPEC lists three options | proposed |

## 12. Risks and limits

- **Not legal advice.** The facts table is a reading of texts at one date. Licenses change: the Gemma terms were
  modified on 2026-04-01. Entries marked "family rule" were not re-read in this pass. P1 needs a maintainer review of
  every catalog entry.
- **The equal-capacity assumption in §8 is a toy.** Real shares come from live adverts.
- **Detection covers the 47 choosealicense.com licenses.** Other SPDX ids are accepted when *declared*, but not
  detected from text.
- **Geography (`GEO`) and user caps (`MAU`) depend on who the requester is,** which the network does not know. They
  are refused only under strict-open, and otherwise reported as obligations.

## Sources

- **Model licenses:**
  - model cards on Hugging Face, read raw for the front matter: Qwen2.5 0.5B/3B/7B/14B/72B, Qwen2.5-Coder-3B,
    Qwen3-8B, microsoft/phi-4, bigcode/starcoder2-15b, jinaai/jina-embeddings-v3,
    deepseek-ai/DeepSeek-Coder-V2-Lite-Instruct;
  - the Qwen Research license text;
  - `meta-llama/llama-models` `models/llama3_2/{LICENSE,USE_POLICY.md}`;
  - the Gemma Terms of Use (gemma.ai/resources/terms, which also says Gemma 4 is Apache-2.0);
  - Mistral AI Non-Production License `MNPL-0.1`.
- **Ollama:** `api/types.go` at `e0e7301`, for the `licenses` per layer.
- **choosealicense.com** (`github/choosealicense.com` at `bec700d`): 47 license templates, `_data/rules.yml` and the
  no-permission page. Content CC BY 3.0, code MIT. Credited in CREDITS.md.
- **licensee** (MIT): Dice similarity, `CONFIDENCE_THRESHOLD = 98`, bigrams against scrambling (issue #602). Only the
  method is reused; no code was copied.
- **SPDX** license expression syntax (annex D).
