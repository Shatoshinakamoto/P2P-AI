# Network sweep jobs (ADR-038 E9a)

Status: **built 2026-12-07** (plan [nexus-network-runtime-plan.md](nexus-network-runtime-plan.md) row E9a, Part C
capability C2). Go gateway only. Opt-in: `GATEWAY_NEXUS_SWEEP=on`.

## 1. Overview

A question about a text far larger than one model's context (a whole repository, a long contract, a log dump) cannot
go into one chat request. A **sweep** cuts the text into slices and asks nodes about the slices in parallel, and stops
as soon as one node gives an answer that is **grounded** in the slice it was shown.

It is the network form of NEXUS Engine's `sweep_exec` (`crates/nexus-runtime/src/sweep_exec.rs`): the same system
prompt, excerpt layout, `ANSWER:` / `EVIDENCE:` / `NOT FOUND` reply format, BM25 slice order and verbatim-evidence
stop rule. With a `nexus/<model>` name ([native lane](nexus-native-lane.md)) the slices go to native NEXUS nodes;
with any other model name they go to whichever nodes serve it, exactly as chat would route them.

## 2. How it works

```mermaid
sequenceDiagram
  participant C as Client
  participant G as Gateway (nexus_sweep.go)
  participant N as Nodes (any that serve the model)
  C->>G: POST /v1/nexus/sweep {model, question, text | documents}
  G->>G: validate, cut slices, BM25 rank
  loop up to `parallel` at once, most likely slice first
    G->>G: key still valid? rate limit + quota (enforce)
    G->>N: chat call (completeOnce): system prompt + one excerpt, temperature 0, no tools
    N-->>G: "ANSWER: … / EVIDENCE: "…"" or "NOT FOUND"
    G->>G: grounded? (evidence verbatim in the slice, answer words in the evidence)
  end
  G-->>C: {status, answer, evidence, answer_slice, records, usage, digests, untrusted: true}
```

1. **Validate.** Every field is allow-listed and bounded (table in section 4). Unknown fields are refused.
2. **Slice.** Each document is cut into slices of at most `slice_bytes`. A slice ends after the last line break in its
   second half when there is one, otherwise at the byte limit moved back to a UTF-8 character boundary. Slices that
   are only whitespace are dropped. Slice ids are `<document id>#<n>` (n from 1; a plain `text` is document `text`).
3. **Rank.** BM25 (k1 = 1.2, b = 0.75) against the question, the same tokens as NEXUS (`normalize`: letters and digits
   lower-cased, everything else one space). Rank 0 is asked first.
4. **Ask.** `parallel` workers take slices in rank order. Each call goes through the gateway's own chat path
   (`completeOnce`), so routing, trust levels, licence and engine filters, failover, key metering and the gateway's
   output cap all apply. The prompt is one excerpt (`[1] (<id>)`), the question before and after it.
5. **Judge.** A reply is parsed line by line after any reasoning marker (`</think>`, `<channel|>`). An answer is
   **grounded** when:
   * its `EVIDENCE` (quotes and a short trailing citation removed) is at least 12 characters after normalisation and
     appears verbatim, after normalisation, in the slice that was shown (a quote split by `...` must appear in order);
   * and every word of the answer of three or more characters (or with a digit) appears in that evidence.
   A grounded answer ends a `until_answered` sweep (remaining calls are cancelled). Anything else is recorded per
   slice as `not_found`, `unverified` (an answer without valid evidence, or a short bare reply), `unparsed` or `failed`.
6. **Stop early** on errors that would fail every later call: `key_revoked`, `quota_exceeded`, `usage_unavailable`,
   `rate_limit_exceeded` (after the usual waits), `model_not_found`, `licence_unsatisfied`. The error is returned.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Route used where the operator did not want it | 404 unless `GATEWAY_NEXUS_SWEEP=on` | NIST CM-7 |
| Text shown to nodes the caller may not use | Key model allow-list (refused model = 404) and the key's trust level raised by `X-P2P-Trust`; no lower-level fallback | OWASP API5, CWE-639, NIST AC-4, SC-24 |
| Cost blow-up / DoS | 24 MiB body cap, 8 MiB text, 4096 slices, 16 parallel calls (and the key's own concurrency slots), 512 answer tokens, 15 min wall time, rate limit and monthly quota checked before **every** call, cancellation when the client leaves | OWASP API4, CWE-400, CWE-770, NIST SC-5 |
| Revoked key keeps sweeping | The key is looked up again before every call | NIST AC-3, CWE-613 |
| Prompt injection in the swept text | System prompt marks excerpts as data; no tools are sent; an injected answer cannot pass the grounding rule unless the slice itself states it | OWASP LLM01, LLM06 |
| Invented answers | Grounding rule (verbatim evidence + answer words in the evidence); answers and candidates are marked `untrusted: true` | CWE-345, OWASP LLM05 |
| Log injection / data in logs | Logs hold counts, key id and status only; answers are cut and stripped of control characters | CWE-117, CWE-532, NIST AU-3 |
| Error details leaking | Per-slice errors are codes only | CWE-209 |

The grounding rule proves that the quoted sentence is in the text and contains the answer. It does not prove that the
sentence answers the question. Treat the answer as a pointer to the evidence, not as a verified fact.

## 4. How to use it

Turn it on (gateway environment):

```
GATEWAY_NEXUS_SWEEP=on
```

Request (any user key; the model must be allowed for the key):

```bash
curl -s https://gateway.example/v1/nexus/sweep \
  -H "Authorization: Bearer $P2P_KEY" -H 'Content-Type: application/json' \
  -d @- <<'JSON'
{"model": "nexus/qwen2.5-7b", "question": "Which port does the admin API listen on?",
 "documents": [{"id": "docs/admin.md", "text": "..."}, {"id": "config.go", "text": "..."}],
 "mode": "until_answered", "slice_bytes": 6000, "parallel": 4, "max_tokens": 128}
JSON
```

| Field | Type | Default | Allowed | Meaning |
|---|---|---|---|---|
| `model` | string | (required) | model name pattern, allowed for the key | Model for every slice (`nexus/<name>` = native NEXUS nodes) |
| `question` | string | (required) | 1-4096 bytes UTF-8 | The question |
| `text` | string | one of text/documents | ≤ 8 MiB in total | One document named `text` |
| `documents` | list | one of text/documents | 1-1024 `{id, text}`; id 1-200 of `A-Z a-z 0-9 . _ / - :`, unique | Several documents; slice ids carry the document id |
| `mode` | string | `until_answered` | `until_answered`, `full` | Stop at the first grounded answer, or ask every slice and return every grounded answer (`answers`, at most 64) |
| `slice_bytes` | integer | 6000 | 512-32768 | Largest slice |
| `parallel` | integer | 4 | 1-16 | Calls in flight at once |
| `max_tokens` | integer | 128 | 16-512 | Answer length per call (`num_predict`; the gateway's output cap still applies) |
| `max_slices` | integer | 4096 | 1-4096 | More slices than this is a 400, never a silent cut |

Response (200):

```json
{"object": "nexus.sweep", "model": "nexus/qwen2.5-7b", "mode": "until_answered", "status": "answered",
 "answer": "8443", "evidence": "The admin API listens on port 8443.",
 "answer_slice": {"slice": 12, "id": "docs/admin.md#3", "rank": 0},
 "slices_total": 140, "slices_asked": 4, "failed_calls": 0,
 "usage": {"prompt_tokens": 6120, "completion_tokens": 88, "total_tokens": 6208},
 "question_sha256": "…", "corpus_sha256": "…",
 "records": [{"slice": 12, "id": "docs/admin.md#3", "rank": 0, "score": 7.912, "status": "answered",
              "job_id": "job-…", "prompt_tokens": 1530, "completion_tokens": 22}],
 "records_dropped": 0, "untrusted": true}
```

`status` is `answered`, `exhausted` (every slice asked, no grounded answer), `timed_out`, or `cancelled`. Without a
grounded answer, `unverified_candidate` may hold the answer from the most likely slice that gave one without valid
evidence. Errors: 400 (body), 401, 404 (route off or model not allowed), 413 (text over 8 MiB), 429 (rate limit or
quota), and the routing errors of chat (for example 503 `no_capacity`) when every call failed.
`corpus_sha256` covers document ids and texts with length prefixes, so it identifies the exact corpus asked.

## 5. Dependencies

Go standard library only; no new module. Reuses the gateway's chat path (`completeOnce`), key checks (`enforce`,
`MayUse`, `requiredTrust`) and the model name pattern. Live runs used `nexus-runtime` from nexus-engine main
`8115f244` (CVE check not applicable: no third-party dependency added; `govulncheck` not run for this change).

## 6. Limitations and known risks

* **Small models rarely follow the reply format.** In the live run, qwen2.5 0.5B replied with a bare `Violet` and once
  quoted an unrelated sentence as evidence for an invented answer. The gateway then returns `exhausted` with an
  `unverified_candidate`, never a false answer. Use a 3B+ instruct model for real sweeps.
* Slices are asked independently: an answer that needs two slices together is not found (NEXUS's local sweep carries
  `NOTE:` lines between cycles; the network sweep does not).
* A `full` sweep of 4096 slices costs 4096 model calls on the key's quota. Set `max_slices` to fail fast on big corpora.
* The grounding rule shows that the evidence is in the text and contains the answer, not that it answers the question.
* The sweep is synchronous: the client waits (at most 15 minutes). A job-style async form may follow.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| 404 `not_found` | `GATEWAY_NEXUS_SWEEP` is off, or the key's allow-list excludes the model (`model_not_found`) | Turn it on; allow the model for the key |
| 400 "more slices than max_slices" | Corpus too big for the limit | Raise `slice_bytes` or `max_slices` |
| `exhausted` with `unverified_candidate` | Model answered without valid evidence | Use a larger model; check `records` for `unparsed` replies |
| 503 `no_capacity` | No node serves the model at the key's trust level | Check `GET /v1/models` and the key's `min_trust` |
| 429 during a sweep | Key rate limit or monthly quota | Lower `parallel`, raise the key's limits |

## 8. Test evidence

* Unit and route tests: `P2P-AI-Gateways/Go/internal/gateway/nexus_sweep_test.go` (slicing, BM25 order, reply
  parsing, grounding, hostile bodies, parallel bound, quota stop, deadline, route off/on, allow-list, no tools sent).
* Live, real gateway + real `nexus-runtime` (qwen2.5 0.5B q8_0):
  [`2026-12-07_093601Z_nexus-sweep-live_4e8d90c`](../../HistoryTest/runs/2026-12-07_093601Z_nexus-sweep-live_4e8d90c/RUN.md)
  (final build: no false answer, injected answer refused, candidate `Violet`),
  [`2026-12-07_093342Z_nexus-sweep-live_4e8d90c`](../../HistoryTest/runs/2026-12-07_093342Z_nexus-sweep-live_4e8d90c/RUN.md)
  (previous build), and the **invalid** run
  [`2026-12-07_093256Z_nexus-sweep-live_4e8d90c`](../../HistoryTest/runs/2026-12-07_093256Z_nexus-sweep-live_4e8d90c/RUN.md)
  (an older gateway answered; it shows the `Blue` gap that led to the answer-in-evidence rule).
* Gateway Go suite: [`2026-12-07_093906Z_gateway_4e8d90c`](../../HistoryTest/runs/2026-12-07_093906Z_gateway_4e8d90c/RUN.md) pass.
