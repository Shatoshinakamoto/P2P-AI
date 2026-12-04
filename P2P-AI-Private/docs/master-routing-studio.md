# Master web app: the routing studio

<!--
  Purpose: the "Routing" tab of master/web. It is a local dry run of routing profiles (P2P-AI brainstorm 08 section 4,
  proposed ADR-045, default amended by proposed ADR-050).
  Trust boundaries: none crossed. The page makes no network calls; pasted JSON is untrusted input and is
  size-capped and strictly validated before use.
  Status: built 2026-12-03 (P2P-AI Pass 7). No server side until ADR-045 adds a gateway endpoint.
-->

**Files:** `master/web/src/routing.ts` (pure math and schema), `master/web/src/pages/RoutingStudio.tsx` (page),
tests `master/web/tests/routing.test.ts` and `RoutingStudio.test.tsx`.

## What it shows

| Area | Content |
|---|---|
| Presets | Starting profiles; every field can be edited afterwards |
| Engine lanes | Per role (planner, worker, verifier, summariser): any combination of Ollama, NEXUS native, NEXUS proxy and a tools node |
| Strategy and ladder | `fixed`, `tiered`, `climb`, `till_solved`, `ladder_up`, `ladder_updown`, `council`, `search`; start and max rung over edge, mid, apex, distributed; skipped rungs; patience, rounds, width |
| Rung model | Cost, latency and success probability per rung, plus the **per-attempt overhead** (prompt re-read, test run) |
| Comparison table | Expected cost, latency and P(solved) of **every** strategy for the current profile; the chosen one is highlighted |
| Best start | The start rung that minimises expected cost for the current model and overhead (`bestStart`) |
| Rounds | `ceil(ln(1 − target) / ln(1 − p))`, the rounds for a till-solved target |
| Profile JSON | Copy out, or paste and Load |

The numbers use the same formulas as P2P-AI `scripts/capacity_model.py` sections 6 and 17. The tests pin the
calculations.md values (climb 10.24, tiered 66.63, apex 64, 9 rounds for p 0.3 at 95 %).

**Which default.** P2P-AI brainstorm 12 §4 shows that climbing from the per-class best start beats the yo-yo ladder
except with a large per-attempt overhead and long runs of one task kind. The preset default is therefore `climb`
(proposed ADR-050).

## Security

* **No network:** the page has no fetch and no save endpoint (no SSRF or CSRF surface). Profiles leave only by copy.
* **Pasted JSON** (CWE-20, CWE-400, CWE-1321):
  * capped at 16 KiB before parsing;
  * parsed with exact key sets, so `__proto__` and unknown keys are refused;
  * values must be enumerated, and numbers bounded.
* **Errors:** validation messages are fixed texts and never echo the input.
* **Rendering:** React text nodes only, with no `dangerouslySetInnerHTML` (CWE-79). Typed probabilities are clamped
  to [0, 1] and the overhead to [0, 1000].
