# 12 · Licence selection, licence detection and licence-based routing: what you accept, what the model is, and what the network will not send your work to

<!--
  Purpose: design the licence end to end — the end user picks the licences they accept (checkbox-style, per
  project and per request), the network detects what a model is actually licensed under without asking, and
  requests are refused or escalated when a model's licence would conflict with the project's. The owner's
  rules: you should decide a project's licence; your work must not go to a model whose licence conflicts with
  it; the end user should see and accept the licences as checkboxes, not read a clause; and auto-detection
  should do the asking where it can and never guess where it cannot.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): the end user's project licence choice and accepted set (stored per
  account and per project, shown in plain language), the model descriptor a node or the gateway publishes
  (untrusted input, CWE-20), the model's own metadata (a file the volunteer controls), the gateway's routing
  and its audit record, and the licence semantics that actually decide a question of law.
  Status: brainstorm 2026-12-03, proposed. Nothing here is built. The licence vocabulary and aggregation exist
  in nexus-engine (UNX-CMP-12 / UNX-SR-22 in docs/features/unx-composite-and-production.md); P2P-AI has
  dependency licence checking only (docs/files/licence-policy.md, docs/commands/licence-review.md) and no
  per-model licence gate. A licence question is a legal one, not a code one: this page makes the choice
  visible, enforced and auditable. It is not legal advice.
-->

## 1. What exists today

| Piece | What it does | The gap |
|---|---|---|
| Nexus's licence registry (`/d/Github/nexus-engine/registry/unx-license-flags.json`, `docs/files/unx-license-flag-table.md`) | 17 licences, each with SPDX id and 11 flags (`permissive`, `commercial-allowed`, `attribution`, `copyleft`, `share-alike`, `non-commercial`, `use-restrictions`, `rail`, `unknown`, `test-fixture`, `per-voice-dataset-license-varies`); aggregation parses SPDX `AND`/`OR`/`WITH` and takes the most restrictive union; `unknown` is never silently dropped | Not reachable from P2P-AI; P2P-AI has its own gateway and node |
| Nexus's composite/export gate (`UNX-CMP-12` / `UNX-SR-22`) | Refuses to export an `.nxm` while the union of inherited flags carries `unknown-licence` or both `commercial-allowed` and `non-commercial`; the operator can record a decision that lifts the block | Proven for NEXUS components, not for P2P-AI routing |
| P2P-AI model descriptors (UMD, page 02 §6) | `"licence": {"spdx": "Apache-2.0", "redistribution": true}` — one SPDX string and one boolean | No flags, no expression, no unknown, no per-use record |
| Ollama-style model info on nodes | A `license` field exists on nodes and is read from `/api/show` on the node | The gateway deliberately drops it: `sanitizeModelInfo` allows only `format`, `family`, `families`, `parameter_size`, `quantization_level`, `general.*` and `capabilities`, and `api_models.go` excludes `license` and `modelfile` because the modelfile names host paths (CWE-200). So the licence is available at the node but **not** on the gateway today |
| `p2p.model_engine` (E1) | `"any"` (default), `"nexus-proxy"`, `"ollama"`; unknown or non-string → HTTP `400 invalid_request`; explicit engine with no eligible node → `no_eligible_node`; `served_model_engine` exposes only the engine kind, never node names | Engine, not licence: there is no way to say "not for this model licence" |
| Agent runs (`agent-runs.md`) | Refusals with codes: `policy_denied`, `no_eligible_node`, 409 `arguments_mismatch`, 409 `content_mismatch`; trust level enforced per run | No licence code in the error family |
| Dependency licence policy (`docs/files/licence-policy.md`, `licence-review.md`, `licence-exceptions.txt`, `scripts/licence_review.py`) | Every shipped dependency checked against verdicts allowed / conditional / denied / review / accepted; `A OR B` takes the better option, `A AND B` the worse; exceptions need a reason, a checker and a date | **Scope: lockfiles only.** It is an engineering check on P2P-AI's own dependencies, not a model-licensing feature. D29/D30 must not claim it |
| Desktop and IDE builds | A third-party-notices gate (`third_party_notices.py --check`) before every build | Build gate, not request routing |

So: licences are understood well enough to gate one class of artifact (NEXUS components) and one class of
dependency (P2P-AI's own). What does not exist is the thing the owner asked for: a per-request decision about
which licences the person accepts, a detection path the gateway can trust, and a routing rule that honours both.

## 2. D29: licence selection (checkboxes) and automatic detection

### 2.1 The end-user choice, in plain language

The desktop app, the web app and `p2pai chat` all show a **licence panel** before the first request that could
carry the project's material:

* One row per licence the network actually offers, with a **checkbox** (or a set of radio buttons when the
  project must satisfy one licence at a time). The row says what the licence permits in the three uses that
  matter to a developer: *use the model*, *copy its outputs into my project*, *redistribute my project*. It
  does not paste the legal text.
* **Default: nothing pre-ticked for commercial redistribution.** A volunteer or user who has not decided is
  asked, not assumed. The one exception is a project the user creates and only runs locally on their own
  machine, where the honest default is "my own licences, nothing from the network".
* **Per project, with a per-request override.** The project holds a set of accepted licences (and a set of
  licences it will never accept). A request can narrow the set, never widen it — the same "approvals can only
  narrow the owner's setting" rule that `approvals.writes` and `approvals.exec` obey in the flow file
  (`universal-sandbox-and-flows-design.md` §6.3, `docs/files/flow-file.md`).
* **A "what this means" line next to the choice**, generated from the flags, not copied from the licence text:
  "Apache-2.0: use, modify, copy outputs, redistribute, keep the notice. Commercial: yes." That is the whole
  point of the checkbox — the person is choosing a *property*, not a document.
* **The choice is stored with the run.** Every answer and every run carries the accepted set the request was
  evaluated against, so the record shows what the person actually agreed to at that moment.

### 2.2 What detection must read, and how much it can know

A model's licence is a property of its **weights and its declared terms**, and no single field is authoritative.
Detection is therefore layered, strongest first:

| Source | What it gives | Trust |
|---|---|---|
| A signed **UMD** descriptor (`licence.spdx`, plus the proposed `flags`, `uses` and `unknown` fields) | The intended answer, signed by the gateway or master key | Highest — the descriptor is what the network advertises and what routing reads |
| A **NEXUS component** record | The 17-licence/11-flag registry entry and the aggregated expression | High for NEXUS components; NEXUS's `unknown-licence` / `licence-conflict` export gate is the model |
| **Weight metadata** — GGUF `license`/`license_name` keys, safetensors metadata, Ollama `license` on `/api/show` | Whatever the volunteer wrote | Medium: free text, often `"mit"`, often empty, often stale. Read, normalised against the registry, and treated as **evidence, not proof** |
| A **licence file at a commit** in the repository that published the weights | The authoritative text, if one exists | High when it parses to a known id; `unknown` when it does not |
| Nothing found | Nothing | `unknown` |

Three rules make this safe:

1. **Unknown is a first-class answer.** Detection returns one of the 17 ids, or `unknown`. It never infers
   "must be permissive" from the absence of a copyleft flag, and never maps an unrecognised string to a
   permissive licence. Nexus's `record.rs` already does exactly this: a declared id is resolved, and a
   multi-part or unmapped licence becomes `license: "unknown"` plus an `unknowns` entry rather than a guess.
2. **Expressions are kept whole.** A model declared `Apache-2.0 AND CC-BY-NC-4.0` is a *combined* set of
   obligations. Aggregation keeps the entire expression as evidence and reduces it with the most-restrictive
   union, so the user must satisfy every part they ship. `A OR B` is different: the user may choose, so the
   accepted set is checked against each branch and the answer records which branch was chosen.
3. **Detection is shown, not hidden.** The panel shows "detected: Apache-2.0 (from the signed UMD)" or
   "detected: unknown (no metadata; the node reported `license: 'custom'")". The person can accept, reject, or
   ask the node's operator to add a descriptor.

### 2.3 The checkbox, in the three surfaces

| Surface | Where the panel is | Default when the user has not chosen |
|---|---|---|
| Desktop app (develop tab, page 10) | A project panel: accepted set, rejected set, "auto-detect" button per model | Ask before the first request that would use a network model |
| Web app (`P2P-AI-Web`) | The project's licence row, next to the project's other permissions | Same; a public chat with no project uses a browser-level default set the account chose |
| `p2pai chat` (`p2pai.md`) | `--licence` (repeatable), `--licence-any` (pick one of a set) and a `--explain-licences` that prints what each choice allows | If neither is given and the run would send project material to a model, the command stops with an exit code and a one-line explanation, not a silent default |

The command line gets the same behaviour as the UI on purpose: a script should have to say which licences it
accepts, or it should refuse, rather than inherit a guess from a terminal history file.

### 2.4 What the accepted set means operationally

An accepted set is not a permission to do anything. It is a **filter the gateway applies before routing**,
plus a record of what the person said. Concretely, the gateway may:

* use the model to read, summarise and answer (the default for an accepted licence);
* **not** copy the model's outputs into a redistributed artifact without a second, explicit check — the same
  rule page 11 §4 gives for sources: the person who will ship the result approves that step;
* **not** use the model to train or improve another model unless the licence says so and the operator allows it
  (the distillation gate precedent in `network-self-training.md` T9).

The licence panel decides the first. The second and third stay human decisions, because they are the ones a
licence is most likely to forbid and the ones a checkbox most likely gets wrong.

### 2.5 D31: licence detection across every format, and licence-pool routing at runtime (model + dataset/component)

D30 routes a request to a *model* whose licence the project accepts. D31 extends the same fail-closed rule to
two realities the current text leaves implicit:

1. **Every format, including our formats.** The detector must resolve a licence for GGUF, safetensors, ONNX,
   PyTorch/checkpoint bundles, Ollama manifests/blobs, NEXUS `.nxm` v2/v2.1 composites, and any merged/adapter
   format the runtime accepts (LoRA/adapter overlays, merged checkpoints, "Frankenmerge"/slice-merge outputs).
   For a NEXUS container the authoritative source is the signed/declared component licence record (the same
   evidence the `UNX-SR-22` export gate reads), not a filename guess. For a merged/composed artefact there is
   no single licence: the resolver produces an **aggregate** (SPDX-style AND of the parts; a per-part record is
   kept as evidence) and the route is allowed only when the *aggregate* satisfies the accepted set. "Unknown"
   on any required part makes the aggregate unknown (fail closed, CWE-20/CWE-116).
2. **Runtime, not only dataset pools (and dataset pools too).** A run may consume more than base weights: it may
   read a dataset, a RAG/index shard, a tool-produced corpus, a distilled/merged component, or a licence-pool
   collection. The runtime must therefore carry a **licence manifest** for every loadable unit it actually uses
   at run time (model weights, adapter, dataset/index shard, merged component), each with `{id/source,
   evidence, licence_id|unknown, scope}`. Routing/selection is then a conjunction:

   - the **model/runtime artefact** licence (or aggregate, for a merge) is acceptable; AND
   - every **dataset/component/pool** the run will read is acceptable for the requested *use* (`train`,
     `redistribute`, `copy-outputs`, inference/serve) under the same accepted/required/deny_use policy; AND
   - the result is recorded (which units, which licences, which decision) without logging prompt/secret content
     (NIST AU-2/AU-3, CWE-532).

   This is what "licensed-pool dataset collection" means in practice: a pool is a named collection whose members
   each carry a licence record; a request may target a pool (or the runtime may compose from one) only when every
   member's licence is compatible with the project's accepted set for the requested use. A merge that combines or
   grows a model from other models/datasets inherits their licence obligations; the runtime never "launders" a
   restrictive or unknown component by merging it into a permissive-looking container.

**Design constraints (non-negotiable, inherited from D29/D30):** fail closed on unknown/missing evidence; no raw
metadata string trusted as a licence id; the caller may only narrow, never widen (CWE-269/NIST AC-6); the
per-part evidence is bounded (count/size) to resist resource abuse (CWE-400/CWE-770); and the licence manifest is
data, not instructions (CWE-116). The existing `unknown`/`licence_conflict`/`licence_denied`/`no_licence_compatible`
outcomes apply per unit; a new `licence_pool_denied` (or equivalent) names the case where the model is acceptable
but a required dataset/component/pool is not.

**Status 2026-12-05:** format-wide detection, grow/merge inheritance and runtime licence pools are built in
nexus-engine (LIC-1..LIC-5, `docs/features/licence-detection-and-pools.md`); project auto-detect (LIC-8) and the
per-project block (LIC-9) in P2P-AI (`docs/features/licence-routing.md` §9). Open: LIC-6, LIC-7, LIC-10, LIC-11.

**Where it lands.** Detection/resolution in the gateway resolver (extend `resolveLicence` inputs to accept NEXUS
component manifests and merge manifests) and in the NEXUS runtime/export path (emit the per-component licence
manifest that D30 already reads). Pool membership/selection is a P2P-AI routing concern (gateway + flow file) fed
by NEXUS-produced manifests; the NEXUS engine owns format parsing and the authoritative per-component record, the
gateway owns the routing decision. Neither side trusts the other's unsigned claim without the evidence class D29
defines.

## 3. D30: licence-based routing

### 3.1 The rule, stated plainly

> Before a request is routed, the project's required licences (what the project can tolerate) and the accepted
> set (what this person has agreed to) are intersected with the model's licence flags. A model that is
> incompatible with the required set is not offered. A model whose licence is `unknown` is not offered to a
> project that requires a named licence, unless the project has explicitly allowed unknown for this request.
> When no compatible model exists, the run fails with a code and a record; it does not fall back to an
> incompatible model.

That last clause is the whole design. Fail closed on licence, exactly as `p2p.model_engine` fails closed on an
unknown engine (`400 invalid_request`), and exactly as agent runs fail closed with `no_eligible_node` when no
node meets the run's trust level. A licence "best effort" would send the work somewhere the project cannot
answer for.

### 3.2 Where the decision is made

The routing profile from ADR-045 and page 08 §4.5 already names allowed engine lanes per role
(`planner`, `worker`, `verifier`, `summariser`) and a strategy. Licence is a **constraint on the same lane
selection**, not a new routing mode:

```json
{
  "licence": {
    "required": ["permissive", "commercial-allowed"],
    "accepted": ["Apache-2.0", "MIT", "BSD-3-Clause", "CC0-1.0", "Apache-2.0 OR MIT"],
    "unknown": "ask",
    "deny_use": ["train"],
    "on_unresolved": "stop"
  }
}
```

* `required` is the project's tolerance, in flag terms, and is what the person set for the project.
* `accepted` is the request's or the account's accepted set, in licence ids and SPDX expressions. A request
  may narrow it; it may not widen the project's `required`.
* `unknown` is the policy for a model whose licence cannot be identified: `ask` (stop and show the panel), `stop`
  (never route), or `allow-this-request` (a deliberate, recorded exception, per run only).
* `deny_use` names uses the accepted set must permit (`train`, `redistribute`, `copy-outputs`), so a model that
  is fine to chat with but not to fine-tune is refused for a training run.
* `on_unresolved` is the same choice for a model whose descriptor is missing altogether.

The key set is fixed and every value is enumerated or bounded, in the same way the `routing_profile` schema is:
adding a licence id that is not in the registry is an error at validate time, not a runtime surprise. The schema
and the gateway evaluation are public gateway code; the studio UI that produces the JSON stays private (ADR-043).

### 3.3 The outcomes, and the codes

| Outcome | Meaning | What the user sees |
|---|---|---|
| `routed` | The model's flags satisfy `required`, are in `accepted`, and allow the uses | Nothing new |
| `licence_denied` | The model is compatible in kind but outside the accepted set, or uses a use the set forbids | "Not used: this model is CC-BY-NC-4.0 and this project requires commercial use." Offer the alternative lanes |
| `licence_unknown` | The licence could not be identified | "Licence unknown for this model. Choose: allow this request, choose a different model, or ask the operator to add a descriptor." |
| `licence_conflict` | The project's `required` and the model's flags cannot both hold (for example the model is non-commercial and the project requires commercial) | "This model cannot be used with this project's licence setting." The strongest conflict is reported, not a list of every flag |
| `no_licence_compatible` | No model in the lane satisfies the constraint | "No model in this lane meets the licence setting." This is a routing outcome, not a tool error |

These reuse the shapes already in the codebase: agent runs refuse with a named code and record the refusal rather
than retrying blindly; `no_eligible_node` already means "the constraint you set cannot be met here". The gateway
records, per run, the model id, the descriptor id it came from, the aggregated flag set, the accepted set used
and the outcome — the same "record, do not silently continue" discipline as the source record in page 11 §2.1.

### 3.4 The built-in conflict rule

The strongest version of the rule should be **on by default and not configurable away per request**, for the
same reason the export gate is: a user can override a routing policy, but they cannot override the rule that a
non-commercial model is not used for a commercial redistribution without a recorded operator decision.

The built-in rule, mirroring `UNX-SR-22`:

* If the aggregated model flags include `unknown` **and** the project's required set names a licence, refuse
  (`licence_unknown`) unless the project explicitly allowed unknown.
* If the flags include both `commercial-allowed` and `non-commercial`, refuse (`licence_conflict`): the
  description is self-contradictory and should not be trusted enough to route on.
* If the model is `non-commercial` and the project's `required` includes `commercial-allowed`, refuse.
* If the model carries `copyleft` or `share-alike` and the project redistributes, that is not necessarily a
  refusal — it may be a *warning* that the project's distribution must adopt the same licence. The panel shows
  it as a consequence of routing, not a block, and the developer confirms once. Copyleft is a fact about the
  model's output, and the project, not the model, decides its own licence.

That last distinction matters: the design should not pretend a model's licence can change the project's licence.
It can only add a condition the project must accept.

### 3.5 What is deliberately not done

* **No legal advice, no automatic determination of a licence from behaviour.** The network cannot tell whether
  an output is a derivative in law. It can check declared licences, flag combinations and uses, and it can make
  the question impossible to ignore.
* **No silent substitution.** If the only compatible model is much worse, the run says so. Falling back to an
  incompatible model to keep a task moving is exactly the failure this page exists to prevent.
* **No licence field on the node's public `/api/show` response.** The gateway already drops `license` and
  `modelfile` because the modelfile names host paths. Detection reads the descriptor and the node's metadata
  through the same sanitised path, and the node's operator can publish a descriptor rather than expose raw
  metadata.
* **No change to what the model sees.** A licence constraint cannot be expressed in the prompt. It is a routing
  and provenance fact, recorded in the run, never injected as text the model might obey.

## 4. Security and abuse

| Threat | Control | Reference |
|---|---|---|
| A node advertises a permissive licence it does not have | Descriptors are signed by the gateway or master key; a node references a descriptor by id; the UMD is signed and its `licence` is part of the signed bytes | CWE-345, CWE-347; page 02 §8 |
| A volunteer's model carries an empty or misleading `license` string | Metadata is evidence only; no metadata alone satisfies a required licence; unmapped text becomes `unknown` | CWE-20, CWE-116 |
| The accepted set is used to launder a bad model | The project's `required` is checked independently of the accepted set, and the intersection — not either alone — decides | CWE-863 (missing authorization), NIST AC-3 |
| A request widens the project's setting | A request can only narrow; the effective set is the strictest of gateway policy, account, project and request, as with the flow file's "strictest of" rule | CWE-269, NIST AC-6/AC-3 |
| Licence data is leaked or spoofed through the API | Detection results are returned per model only to a caller allowed to see that model; node names are not exposed for a licence filter (`served_model_engine` already withholds node names) | CWE-200 |
| A run is recorded without the decision | Every refusal and every route records model, descriptor, flags, accepted set and outcome; prompts and tool arguments are never logged | CWE-532, NIST AU-2/AU-3 |
| The checkbox is a false sense of safety | The panel says what the licence permits per use, shows detection source and confidence, and leaves redistribution and training to a human check | OWASP ASVS V5.1; NIST SP 800-63B is about authentication, not licences — the analogue is *explicit user consent*, and this is that |
| Someone uses the licence panel to block a model they dislike | It is a constraint the user sets, not a global ban; a project-level block is shown and reversible, and the account can be asked to change it | NIST AC-6 (least privilege), CM-7 |
| Legal exposure from a wrong automatic call | The gateway never asserts a legal conclusion; it records declared facts and the decision taken. The operator and the person who ship the result remain the decision-makers | The page 11 §4 rule: the network fetches or routes; the person who will ship the result approves |

## 5. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | The 17-licence / 11-flag registry and the SPDX aggregation in a P2P-AI test: every declared id resolves, an unmapped string becomes `unknown`, `AND` takes the worst part and `OR` records the chosen branch | 100 % of the registry ids resolve; 100 % of unmapped inputs produce `unknown`, never a permissive default | The registry is the single source; a new id needs a registry entry first |
| 2 | Routing on a synthetic 20-model set with planted licences: one permissive, one NC, one copyleft, one unknown, one contradictory | `licence_denied`, `licence_conflict`, `licence_unknown` and `no_licence_compatible` fire in the right order; no incompatible model is ever chosen | Off by default until the experiment passes; the current engine filter is untouched |
| 3 | The checkbox panel on three real projects: one permissive, one copyleft, one with a model whose metadata is empty | Every request shows the detected source and the accepted set; a model outside the set is refused before the first token; the refusal names the reason | The panel is a default, not a global setting; the account can change it |
| 4 | `p2pai chat --licence` against a fake gateway that returns a forbidden model | Exit code and a one-line reason; the fake gateway records the accepted set the client sent | No default set when project material is present |
| 5 | A real NEXUS component with `unknown-licence` through the P2P-AI path | The model is refused or escalated to `licence_unknown`; it never reaches a run | Reuse Nexus's own gate where the component is an `.nxm` export |

## 6. What this changes in code

* **Detection.** A new gateway resolver that, for a model id, returns one of the 17 registry ids or `unknown`,
  with the source (UMD, NEXUS component, weight metadata, none) and the whole SPDX expression kept as evidence.
  It reads the signed descriptor first; node metadata only as fallback; never the raw `/api/show` `license`
  string unnormalised.
* **The profile.** ADR-045's `routing_profile` gains a `licence` block with the fixed keys above, or the profile
  moves to a `routing_profile: 2` if the block changes the schema's fixed key sets. Either way the schema stays
  strict and the studio UI is the only producer of it.
* **Routing.** The lane selector intersects the allowed engines with the licence decision and records the
  outcome per role. `p2p.model_engine` keeps its exact contract (`any` | `nexus-proxy` | `ollama`, `400
  invalid_request` otherwise); licence is additive on top, so a caller that does not set it behaves exactly as
  today. `served_model_engine` still exposes only the engine kind.
* **The flow file.** An optional `licence` key in `P2P-AI.md`, documented in `docs/files/flow-file.md` "Every
  key" and `universal-sandbox-and-flows-design.md` §6.3, with the same strict-key and strictest-of rules. A
  project that sets it and a request that narrows it produce one effective set, recorded per run.
* **The CLI.** `p2pai chat` gets `--licence`, `--licence-any` and `--explain-licences`, and stops with a
  documented exit code when project material would go to an unresolved model.
* **Docs.** `docs/features/licence-routing.md` when built, with the registry table, the detection sources, the
  outcome codes and the operator decision procedure; this page is the brainstorm. Page 11 §4 stays the source
  rule for *sources*; this page is the same rule for *models*.
* **nexus-engine (already exists, reused).** The registry, the aggregator and the `UNX-SR-22` export gate are
  the vocabulary and the built-in conflict rule. If the P2P-AI resolver needs a shared implementation, the
  registry file and the aggregation function are the thing to port, not a new licence list.

**Open question for when it starts:** whether the accepted set lives on the account (one choice for all
projects) or only on the project (a shared account may have different needs per client). The design above
allows both, with the project as the default and the account as a fallback, but the storage and the "who may
change it" rule need a decision before the first build.