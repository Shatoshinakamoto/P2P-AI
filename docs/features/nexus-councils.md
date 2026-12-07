# Network councils (ADR-038 E9c)

Status: **built 2026-12-07** (plan [nexus-network-runtime-plan.md](nexus-network-runtime-plan.md) row E9c, Part C
capability C4). Go gateway only. Opt-in: `GATEWAY_NEXUS_COUNCIL=on`.

## 1. Overview

A council asks one question to several **seats** (2-9 model calls on the network, each with its own model, optional
role, weight and veto) and judges their answers with a **quorum rule**. The caller gets the winning answer and
whether the council **approved** it, with a per-seat record and a receipt digest.

NEXUS Engine defines the quorum rules (`fourth_mode.rs` `QuorumVotingRule`) but scores seats without calling models.
Here every seat is a real model call routed by the gateway, and the vote comes from what the models said. The rule
names are NEXUS's: `majority`, `supermajority`, `unanimous`, `weighted_consensus`, `arbiter_veto`.

## 2. How it works

```mermaid
sequenceDiagram
  participant C as Client
  participant G as Gateway (nexus_council.go)
  participant N as Nodes
  C->>G: POST /v1/nexus/council {question, seats, voting_rule, ballot?}
  par every seat
    G->>N: "ANSWER: … / REASON: …" (seat model, role in the system prompt, no tools)
  end
  G->>G: group equal answers
  opt ballot and the seats disagree
    par every seat
      G->>N: lettered distinct answers → "VOTE: <letter>"
    end
  end
  G->>G: tally by the voting rule
  G-->>C: {status, answer, support, groups, seats, distinct_nodes, distinct_models, receipt_sha256, untrusted}
```

1. **Round 1.** Every seat answers in parallel through the gateway's chat path (`nexusJobCall`: key re-checked, rate
   limit and quota before the call, no tools, temperature 0). A short bare reply counts as the answer.
2. **Grouping.** Two answers agree when, after normalisation (letters and digits, lower case), they are equal or one
   contains the other as whole words ("Paris" and "It is Paris" agree; "Paris" and "Parisian" do not).
3. **Ballot (optional, `ballot: true`).** When there are two or more groups, every seat sees the lettered distinct
   answers and replies `VOTE: <letter>`. A seat then supports the group it voted for; an invalid vote abstains.
4. **Tally.** The group with the most weighted support (then most seats) wins. Seats that failed, gave nothing
   parsable or no valid vote **abstain but still count** in the denominator (fail closed).

| Rule | Approved when |
|---|---|
| `majority` (default) | the winner has more than half of **all** seats |
| `supermajority` | winner seats / all seats ≥ `pass_threshold` (default 0.67) |
| `unanimous` | every seat supports the winner |
| `weighted_consensus` | winner weight / total weight ≥ `pass_threshold` |
| `arbiter_veto` | weighted ratio ≥ `pass_threshold`, and every `veto` seat supports the winner (a veto seat that failed or abstained vetoes) |

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Route used without the operator's consent | 404 unless `GATEWAY_NEXUS_COUNCIL=on` | NIST CM-7 |
| Seats on models or nodes the key may not use | Every seat model must be allowed for the key (else 404); trust level and `X-P2P-Trust` on every call | CWE-639, NIST AC-4 |
| Cost blow-up | 2-9 seats, at most two rounds (18 calls), 8 KiB question, 64 KiB context, 1024 answer tokens, 10 min wall time; rate limit and quota before every call; a quota, key or model error stops the council | CWE-400, CWE-770, OWASP API4 |
| Prompt injection via context or candidates | Marked as data in the prompt; no tools; roles are an allow-listed short text | OWASP LLM01, LLM06, CWE-20 |
| Node identity leak | Only the count of distinct serving nodes is returned | CWE-200 |
| Tampered records | `receipt_sha256` over the question digest, rule, threshold, seats, their support and the outcome | NIST AU-10 |
| Trusting model output | Answers are marked `untrusted: true` | OWASP LLM05 |

**Correlated failures.** A council guards against *independent* mistakes. Seats that share a model (or a node) share
its failures: in the live run all three seats of one 0.5B model followed the same prompt injection and a unanimous
council approved it. The response reports `distinct_models` and `distinct_nodes`; use different models for real
decisions, and treat a council's approval as evidence, not proof.

## 4. How to use it

```
GATEWAY_NEXUS_COUNCIL=on
```

```bash
curl -s https://gateway.example/v1/nexus/council -H "Authorization: Bearer $P2P_KEY" \
  -H 'Content-Type: application/json' -d '{
  "question": "Is this clause enforceable under EU consumer law?",
  "context": "…clause text…",
  "seats": [{"model": "nexus/qwen2.5-7b", "role": "consumer lawyer"},
            {"model": "llama3.1:8b", "role": "contract lawyer"},
            {"model": "mistral:7b", "role": "skeptical reviewer", "veto": true}],
  "voting_rule": "arbiter_veto", "pass_threshold": 0.6, "ballot": true}'
```

| Field | Type | Default | Allowed | Meaning |
|---|---|---|---|---|
| `question` | string | (required) | ≤ 8 KiB UTF-8 | The question |
| `context` | string | none | ≤ 64 KiB | Data every seat sees (marked as data) |
| `model` | string | none | model name | Default seat model |
| `seats` | list | (required) | 2-9 of `{model?, role?, weight?, veto?}` | `role` 1-64 of letters, digits, space, `- _ . , ' ( )`; `weight` 0.1-10 (default 1); `veto` only with `arbiter_veto` (which needs one) |
| `voting_rule` | string | `majority` | see table above | Quorum rule |
| `pass_threshold` | number | 0.67 | 0.5-1 | For `supermajority`, `weighted_consensus`, `arbiter_veto` |
| `ballot` | bool | false | | Run the vote round when seats disagree |
| `max_tokens` | integer | 256 | 16-1024 | Answer length per call |

Response (200): `{object: "nexus.council", status: approved | rejected | no_answer, answer?, voting_rule, rounds,
support: {seats, of, seat_ratio, weighted_ratio, threshold}, veto_by_seat?, groups: [{answer, seats, weight,
members}], seats: [{seat, model, role?, weight, veto?, status: answered | unparsed | failed, answer?, reason?, group,
vote?, supports, job_ids?, error?, prompt_tokens, completion_tokens}], distinct_nodes, distinct_models, usage,
question_sha256, receipt_sha256, untrusted: true}`. Errors: 400, 401, 404 (off, or a seat model not allowed), 429,
and the first call error when every seat failed.

## 5. Dependencies

Go standard library only; no new module. Reuses the sweep parsing helpers (`nexus_sweep.go`) and the chat path.

## 6. Limitations and known risks

* Correlated failures (section 3). The gateway does not yet force seats onto different nodes; it reports how many
  served them.
* Grouping is lexical. Two correct answers phrased differently ("144" and "one hundred forty-four") are two groups;
  use `ballot: true` to let the seats merge them by vote.
* The ballot shows the candidates without saying which seat wrote them, but a seat may recognise its own answer.
* Synchronous: the client waits (at most 10 minutes).

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| 404 | `GATEWAY_NEXUS_COUNCIL` off, or a seat model not allowed for the key | Turn it on; allow the models |
| 400 "arbiter_veto needs…" | No seat has `veto: true` | Mark the arbiter seat |
| `no_answer` | No seat gave a parsable answer (or no valid votes in the ballot) | Use larger models; check `seats[].status` |
| `rejected` although most seats agree | Failed seats count in the denominator | Check `seats[].error`; add capacity |

## 8. Test evidence

* Unit and route tests: `P2P-AI-Gateways/Go/internal/gateway/nexus_council_test.go` (validation, parsing, grouping,
  every rule, veto fail-closed, ballot, quota stop, receipt, route off/on, allow-list, no node names, no tools).
* Gateway Go suite: [`2026-12-07_100142Z_gateway_ca201f6`](../../HistoryTest/runs/2026-12-07_100142Z_gateway_ca201f6/RUN.md) pass.
* Live: [`2026-12-07_100007Z_nexus-council-live_ca201f6`](../../HistoryTest/runs/2026-12-07_100007Z_nexus-council-live_ca201f6/RUN.md)
  (real gateway + real `nexus-runtime`, qwen2.5 0.5B q8_0: four councils approved; the injection case shows the
  correlated-failure limit).
