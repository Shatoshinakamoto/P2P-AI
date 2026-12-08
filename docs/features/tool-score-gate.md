# Tool-call scorecard as an admission gate (tool-capability item 12)

Added 2026-12-08 (thread "Finish remaining cloud roadmap items", universal roadmap pass). Opt-in: off unless
`GATEWAY_TOOL_SCORE_MIN` is above 0.

## 1. Overview

`scripts/toolcall_scorecard.py` measures how well a model calls the project's tools (30 fixed tasks). Until now the
result was only printed. A model that fails it still got every tool an agent run asked for, including tools that
write files or run commands. The gate closes that gap: below the operator's minimum, a model gets read-only tools only.
The scores file is also the "score stored with each model" that item 9 (escalation to a larger model) needs.

## 2. How it works

```mermaid
flowchart LR
  S[toolcall_scorecard.py --save-score FILE] --> F[(scores file)]
  F -->|start-up, validated| G[gateway ToolScoreGate]
  R[POST /v1/agents/runs or chat tool use] --> P[parseRunTools: key, role, exec policy]
  P --> C{write or exec tool asked?}
  C -->|no| OK[run starts]
  C -->|yes| D{model in ALLOW or score >= MIN?}
  D -->|yes| OK
  D -->|no or unscored| X[403 model_below_tool_score]
```

- A tool is gated when it writes the workspace (`Write`) or runs caller-chosen code (`Exec` but not `ExecFixed`;
  the fixed git status, diff and log tools stay available).
- The check runs in `startRunFromBody`, which `POST /v1/agents/runs` and inline chat tool use share, after the
  key, role and exec-policy checks, so it can only remove access.
- The file is read once at start-up; restart the gateway after re-scoring.

Code: `P2P-AI-Gateways/Go/internal/gateway/tool_score_gate.go`; script: `scripts/toolcall_scorecard.py`
(`--save-score`).

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A weak model writes wrong files or runs wrong commands | Write and exec tools need a measured minimum | NIST AC-6, CM-7; OWASP LLM06 (excessive agency) |
| Unscored or renamed model slips through | No score = below the minimum | CWE-636, fail closed |
| Someone rewrites the scores file to lift a model | The gateway refuses a file writable by group or others, checked on the open handle; the script writes 0600 | CWE-732, CWE-367 |
| A malformed or huge file disables the gate silently | Strict JSON with unknown keys refused, version 1, 1 MiB and 4,096 models at most, scores 0-100, names by the model-name rule; any error stops start-up | CWE-20, CWE-770 |
| The refusal leaks the score table or file path | The 403 names the rule and the setting only | CWE-209 |
| A half-written file after a crash | The script writes a temporary file in the same folder and renames it; links are refused | CWE-367, CWE-59 |

## 4. How to use it

```bash
# 1. Score the models your nodes serve (plain mode, the whole task set)
python scripts/toolcall_scorecard.py --model qwen2.5-coder:7b --ollama-url http://127.0.0.1:11434 \
  --save-score /etc/p2p-ai/tool-scores.json
python scripts/toolcall_scorecard.py --model llama3.2:1b --save-score /etc/p2p-ai/tool-scores.json
# 2. Gateway environment
GATEWAY_TOOL_SCORE_MIN=60
GATEWAY_TOOL_SCORES_FILE=/etc/p2p-ai/tool-scores.json
GATEWAY_TOOL_SCORE_ALLOW=my-finetune:3b    # optional override
```

The file the gateway reads:

```json
{"version": 1, "models": {"qwen2.5-coder:7b": 82.5, "llama3.2:1b": 31.0}}
```

## 5. Dependencies

Go and Python standard libraries only. No new third-party package; nothing new to CVE-check (2026-12-08).

## 6. Limitations and known risks

- The score measures the model through one Ollama in plain or assist mode; a different quantisation of the same tag
  can score differently. Score the tags your nodes really serve.
- Autopilot missions start their runs inside the gateway and are not gated in this version; their checks and
  approvals still apply.
- Connector tools (ADR-058) and helper runs (`spawn_agent`) follow their own policies; a helper started through
  `startRunFromBody` is gated like any run.
- The assist model of item 9 is still chosen by the operator's list, not by the score.

## 7. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| Gateway refuses to start: `GATEWAY_TOOL_SCORE_MIN needs GATEWAY_TOOL_SCORES_FILE` | Set the file, or set the minimum to 0. |
| Start-up error `must not be writable by group or others` | `chmod 600` the scores file. |
| Run start answers 403 `model_below_tool_score` | Score the model (`--save-score`), pick a stronger model, use read-only tools, or add it to `GATEWAY_TOOL_SCORE_ALLOW`. |
| `--save-score` exits 2 | The existing file is not a valid scores document, is a link, or `--only` was given. |

## 8. Test evidence

- Gateway tests `tool_score_gate_test.go` (file parsing, gate decisions, start-up validation incl. permissions) and
  script tests `test_toolcall_scorecard.py` (`--save-score` write, merge, refusals): see the run folders listed in
  the CHANGELOG entry of 2026-12-08.
