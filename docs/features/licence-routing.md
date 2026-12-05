# Licence selection, detection and routing

Status: in progress. The licence registry and conflict rules are built (commit `0d779d60`, `P2P-AI-Gateways/Go/internal/licence/`); the flow file `licence` block is built 2026-12-04 (ADR-046 detection, ADR-047 routing; brainstorm page 12 §3.2). The gateway bridge (flow → Requirement/Accepted), agent-run wiring, request-level parser, catalogue validation, and CLI flags were built 2026-12-04 (commit `7be8c74b`). Still open: the `routing_profile` licence block and lane-selection intersection, and the desktop/web checkbox UI.

## 1. Overview

The licence system answers three questions before a model runs:

1. **What does the person accept?** — a set of accepted licences and required flags, per project, per request, and per account.
2. **What licence does the model have?** — detected from the signed UMD descriptor, weight metadata, or a NEXUS component record; `unknown` when nothing resolves.
3. **Can this model serve this request?** — the intersection of (1) and (2) against the built-in conflict rule.

The built-in conflict rule is the same as UNX-SR-22's export gate: a model whose flags include `unknown` is not routed when the project's `required` set names a specific licence; a model that carries both `commercial-allowed` and `non-commercial` is refused as self-contradictory. These rules cannot be overridden per request, only overridden at the gateway policy level with a recorded operator decision.

## 2. The registry

The registry mirrors nexus-engine UNX-CMP-12 (`registry/unx-license-flags.json`). 17 licences, 11 flags:

| Flag | Meaning |
|---|---|
| `permissive` | No obligations beyond attribution |
| `commercial-allowed` | May be used in commercial products |
| `attribution` | License notice must be retained |
| `copyleft` | Derived works must use the same licence |
| `share-alike` | Outputs must be shared under the same licence |
| `non-commercial` | May not be used in commercial products |
| `use-restrictions` | Some uses are forbidden |
| `rail` | Redistributable AI Library clause |
| `unknown` | Licence could not be identified |
| `test-fixture` | Test-only artefact |
| `per-voice-dataset-license-varies` | Licence varies per voice or dataset |

Detection returns one of the 17 ids or `unknown`. It never infers a permissive licence from the absence of a copyleft flag, and never maps an unrecognised string to a permissive default (CWE-116, NIST CM-7).

## 3. The flow file `licence` block

Built 2026-12-04. A project's `P2P-AI.md` may include a `licence` key:

```yaml
licence:
  required: [permissive, commercial-allowed]
  accepted: [apache-2.0, mit, "Apache-2.0 OR MIT"]
  unknown: stop
  on_unresolved: stop
  deny_use: [train, redistribute, copy-outputs]
```

All five keys are optional; a block with only `unknown: stop` is valid. The block is validated against the registry vocabulary at parse time (`flow_invalid` on a flag or id the registry does not know), and the flow's values are checked against the owner's ceiling at policy-apply time (`policy_narrow_only` when the flow tries to widen the accepted set, loosen an unknown policy, or drop a deny_use entry).

The effective block is the key-by-key intersection of the preset, the file, and the policy, recorded in `Sources` as `file` or `file+policy`.

### Files

| File | Role |
|---|---|
| `P2P-AI-Gateways/Go/internal/licence/licence.go` | Registry, flag set, `ParseExpression`, `Flags()`, `Uses()` |
| `P2P-AI-Gateways/Go/internal/flow/schema.go` | `Flow.Licence`, `LicenceSettings` struct, `parseLicence` validation |
| `P2P-AI-Gateways/Go/internal/flow/policy.go` | `Policy.Licence` ceiling, `applyPolicy` narrow-only check + default fill |
| `P2P-AI-Gateways/Go/internal/flow/presets.go` | `CloneLicenceSettings()` deep copy |
| `P2P-AI-Gateways/Go/internal/flow/licence_test.go` | Parse, policy-narrow, and round-trip tests |

## 4. Routing outcomes

When the lane selector runs (open), each candidate model produces one of:

| Code | Meaning |
|---|---|
| `routed` | Model passes all checks; nothing new |
| `licence_denied` | Model is in the accepted set but a use it permits is forbidden by `deny_use` |
| `licence_conflict` | Model's flags contradict the project's `required` (e.g. non-commercial model, commercial project) |
| `licence_unknown` | Model's licence resolved to `unknown` and the project did not allow unknown |
| `no_licence_compatible` | No model in the lane passes the constraint |

A refusal records model id, descriptor id, aggregated flags, the accepted set used, and the outcome. It does not retry with a different model (CWE-532, NIST AU-12).

## 5. CLI flags (built 2026-12-04)

`p2pai chat` accepts:

| Flag | Argument | Repeatable | What it does |
|---|---|---|---|
| `--licence` | ID or SPDX expression | yes | Adds the id/expression to the request's accepted set. Narrows the project's set; never widens it. |
| `--licence-any` | `ID1,ID2` (OR expression) | yes | Adds an OR expression to the accepted set: the gateway routes to a model whose licence matches any of the named ids. |
| `--licence-required` | FLAG (from `Flags()`) | yes | Adds a required flag the model must carry (e.g. `commercial-allowed`). |
| `--licence-deny-use` | USE (`train`, `redistribute`, `copy-outputs`) | yes | Adds a use to the `deny_use` list; the gateway refuses the model for that use. |
| `--licence-unknown` | `stop`, `ask`, or `allow-this-request` | no (last wins) | Sets the `unknown` policy: `stop` = never route an unknown-licence model; `ask` = stop and show the panel; `allow-this-request` = deliberately accept unknown for this run only. |
| `--explain-licences` | — | no | Prints a one-line plain-language description for each id in `--licence` and `--licence-any`, then exits without sending a request. Uses a local mirror of the 17-id registry; unknown ids are shown as-is with a note. |

When project material would be sent to a model whose licence resolved to `unknown` and `unknown: stop` is in effect, the gateway returns a `licence_unknown` refusal (503 `licence_unsatisfied`); the client prints the gateway's message to stderr and exits 1.

**Client-side registry mirror** (`P2P-AI-Clients/Go/cmd/p2pai/main.go`): the `licenceInfoMirror` map holds all 17 ids with their SPDX string, flags, and a plain-language `Plain` line. It is used only by `--explain-licences` so that command works offline. `TODO(security)`: add a CI check that the mirror and the gateway's `internal/licence/licence.go` registry stay in sync.

## 6. Desktop / web checkbox UI (open)

The licence panel shows, per model, the detected source and confidence, and per project, the accepted and required sets. The panel is the producer of the flow file `licence` block; the gateway is the enforcer. A project-level block is reversible by the owner; the built-in conflict rule is not.

## 7. Security notes

- **CWE-20 / CWE-116**: unrecognised licence strings become `unknown`, never a permissive default.
- **CWE-863 / NIST AC-3**: the intersection of required and accepted decides, not either alone; a request may only narrow the project's set.
- **CWE-15 / NIST AC-6 / CM-7**: the flow file is narrow-only against the owner's ceiling; `policy_narrow_only` is the error code on any widening attempt.
- **CWE-345**: the UMD descriptor is signed by the gateway master key; a node references it by id, so a volunteer cannot advertise a licence the gateway did not sign.
- **CWE-532 / NIST AU-12**: every refusal and every route records the decision; prompts and tool arguments are never logged.

## 8. Test evidence

`internal/licence/licence_test.go` — 14 tests including `TestTwentyModelSyntheticSet` and `TestAllIdsResolveEveryCase` (all 17 registry ids resolve; all unmapped inputs produce `unknown`).

`internal/flow/licence_test.go` — 3 tests: `TestLicenceBlockParse` (10 subtests covering all 5 keys, type errors, unknown ids/flags), `TestLicencePolicyNarrow` (7 subtests covering within-ceiling, widening, flag outside ceiling, more-permissive unknown, equal unknown with deny_use, dropping a deny_use, nil ceiling), `TestLicenceBlockRoundTrip` (YAML/JSON/TOML via `Convert` + `Parse`).
