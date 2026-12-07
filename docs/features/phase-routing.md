# Phase routing: eco power mode and draftless decoding hints (P11-5, P11-7)

Status: built 2026-12-07 from the cloud, opt-in (`GATEWAY_PHASE_ROUTING=on`; node keys `power_mode`,
`draftless_spec`). Design: arena-nexus-engine `P2P-AI/09-agent-locality-exact-decoding-escalation-and-credit.md`
sections 4 and 7. Measurements on real hardware are still to do (section 8).

## 1. Overview

Two kinds of node can make some requests cheaper without changing any model:

* **Eco nodes (P11-7).** Decode is limited by memory bandwidth, so a GPU power cap barely slows it. Published
  numbers put a ~70 % cap at about 25 % less energy per decoded token for a 3-6 % decode loss. Prefill is
  compute-bound and slows more. An owner who capped their GPU can say so, and short-prompt work goes there.
* **Draftless decoding (P11-5).** Some engines can speed up decoding exactly, with no draft model:
  * `ngram` / `prompt_lookup` draft tokens by copying from the prompt;
  * `mtp` uses the model's own multi-token heads;
  * `grammar_jump` skips the tokens a JSON schema fixes. Over the gateway's 72 tools, about 63 % of a tool call's
    characters are fixed by the schema.

  These pay most on copy-heavy steps, like the agent step right after a `read_file`, and on tool calls.

## 2. How it works

```mermaid
flowchart LR
  N[Go node config<br/>power_mode, draftless_spec] -->|capabilities| G[Gateway node entry<br/>PowerEco, Draftless]
  R[Request or agent step] --> P{GATEWAY_PHASE_ROUTING=on}
  P -->|reorder inside each tier| L[Planned node list]
```

* **Node.** The owner sets `power_mode: "eco"` and/or `draftless_spec: [...]` in the Go node's config (allow-list:
  `ngram`, `prompt_lookup`, `mtp`, `grammar_jump`). The node sends them as capabilities. A node without them sends
  nothing new.
* **Gateway.** It parses the hints with the same allow-list, and drops anything else silently. With
  `GATEWAY_PHASE_ROUTING=on`, each tier of the planned list is sorted stably by two rules:
  1. **Draft match first.** An agent step whose previous tool call was `read_file` prefers `ngram`,
     `prompt_lookup` or `mtp`. A request that offers tools prefers `grammar_jump`.
  2. **Eco rule.**
     * Prompts under 2,048 tokens (decode-heavy) put eco nodes first.
     * Prompts of 8,192 tokens or more (prefill-heavy) put eco nodes last.
     * Prompts in between are left alone.
* **Placement.**
  * Plain requests: after fit routing (NR-15).
  * Agent runs: after the run's ladder rung, and before run-node affinity (P11-2), so a warm prompt cache still
    wins.

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| A node lies about its hints to attract work | Hints only reorder inside a tier, after every trust, licence and origin filter. They never add, drop or move a node across tiers. Fit routing's own timing still measures the node. | NIST AC-4, AC-6; CWE-345 |
| Malformed or huge hint lists | Allow-listed words, at most 8 entries read, duplicates dropped. The node refuses bad values at start (fail closed). | CWE-20, CWE-400; NIST CM-6 |
| The app changes GPU power limits | Never: the node only declares what the owner did with the vendor's tool. Power limits need administrator rights and the owner's yes (nexus-engine GPU safety rules). | NIST AC-6 |
| Unbounded per-run state | The "last tool" note is a gateway tool name in a bounded map (4,096 runs, 48 h), dropped at run end. | CWE-770 |
| Hints in logs | No hint is logged. | CWE-532 |

Following these controls does not by itself make the system compliant with any standard; that needs an assessment.

## 4. How to use it

Node config (`node.json`, Go node):

```json
{
  "power_mode": "eco",
  "draftless_spec": ["ngram", "grammar_jump"]
}
```

Gateway (`environment:` in compose):

```yaml
GATEWAY_PHASE_ROUTING: "on"   # default off
```

Set `power_mode` only after you have capped the GPU yourself, for example with `nvidia-smi -pl` as administrator,
following your vendor's instructions. Set `draftless_spec` only to modes your engine really has turned on.
Ollama does not expose n-gram drafting today, so these modes are mainly for NEXUS (nexus-proxy / native) lanes.

## 5. Dependencies

Go standard library only. No new module, so there is nothing new to check for CVEs (checked 2026-12-07).

## 6. Limitations and known risks

* The thresholds (2,048 / 8,192 tokens) and the 63 % figure come from the pass-11 model and published third-party
  measurements, not from this network.
* Hints are claims. A node that says `ngram` but does not draft is only as fast as it really is. Turn on
  `GATEWAY_FIT_ROUTING` too, so measured speed corrects the order over time.
* When fit routing is on, phase routing runs after it inside each tier, so a hint can move a node above a slightly
  faster one.
* Ollama `ADAPTER` / base-digest affinity (P11-6) is not built. It needs a PC measurement first.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| Node stops at start: `power_mode must be empty or "eco"` | a typo or another word | use `"eco"` or remove the key |
| Node stops at start: `draftless_spec entries must be distinct values of ...` | an unknown mode or a duplicate | use only `ngram`, `prompt_lookup`, `mtp`, `grammar_jump`, once each |
| Gateway stops at start: `GATEWAY_PHASE_ROUTING must be off or on` | another value | use `on` or `off` |
| Order does not change | phase routing off, or the request is in the 2,048-8,191 token band with no draft match | check the setting and the request size |

## 8. Test evidence

* Cloud: `phase_routing_test.go` (allow-list, hostile input, order rules, the agent step after `read_file`, config)
  and Go node `phase_hints_test.go`. `HistoryTest/runs/` entry in the PR.
* Still to measure on the owner's PC (P11-5 / P11-7 falsifiers in chapter 09):
  * `apply_patch` steps with n-gram drafting on and off, outputs compared byte for byte;
  * decode speed at stock and a 70 % power cap. The hint is not worth it if decode drops below 90 % of stock.
