# scripts/toolcall_scorecard.py

Measures how well one Ollama model calls the project's tools: 30 fixed tasks, a score per kind of task and in total.
Added 2026-11-11 at the maintainer's request (Pheonix), item 7 of
[../features/tool-capability-plan.md](../features/tool-capability-plan.md). Needs Python 3.9+ (standard library only)
and a reachable Ollama with the model pulled. No root, no Docker.

```
python scripts/toolcall_scorecard.py --model TAG [--ollama-url URL] [--tasks FILE] [--only KIND]... [--assist] [--min-score N] [--timeout S] [--num-predict N] [--json] [--save-score FILE]
```

| Flag | Default | Allowed | What it does |
|---|---|---|---|
| `--model` | required | an Ollama tag such as `qwen2.5:3b` (letters, digits, `. _ / - :`) | The model to score. |
| `--ollama-url` | `http://127.0.0.1:11434` | `http://` or `https://`, a host, no `user:password@` | Base URL of the Ollama. For the bundled Ollama add `deploy/compose.ollama-port.yml` and use `http://127.0.0.1:11500`. **Security:** the tasks (no project data) are sent to this address; point it only at an Ollama you run. Plain `http` is for loopback. Redirects are refused. |
| `--tasks` | `deploy/toolcall-tasks.json` | a file of at most 1 MiB | The task file ([../files/toolcall-tasks.md](../files/toolcall-tasks.md)). |
| `--only` | all kinds | `select`, `args`, `chain`, `decline`; may be repeated | Run only these kinds. |
| `--assist` | off | | Apply two of the gateway's helpers for small models: at most 8 tools per task (word match with the request, `suggest_tools` always kept) and one example call in each tool's description. Run with and without it to see what the helpers are worth for a model. |
| `--min-score` | 0 | 0-100 | Exit 1 when the total percent is lower. Use it as a gate in a batch. |
| `--timeout` | 120 | 1-3600 | Seconds per model call. |
| `--num-predict` | 256 | 16-4096 | Most tokens per answer. |
| `--json` | off | | Print the report as JSON (`object: toolcall.scorecard`, `score`, `tasks`). |
| `--save-score` | off | a regular file path (not a link); refused with `--only` | Also store the total percent under the model's name in this file, the scores file of the gateway's admission gate (`GATEWAY_TOOL_SCORES_FILE`, [../features/tool-score-gate.md](../features/tool-score-gate.md)). An existing file is validated first and merged; the new file is written with mode 0600 and moved into place atomically. **Security:** the gateway trusts this file to decide who gets write and exec tools; keep it owner-writable. Exit 2 when the file is not a valid scores document. |

## What is measured

| Kind | Tasks | A task passes when |
|---|---|---|
| `select` | 10 | the first call names the expected tool and its arguments fit the schema |
| `args` | 8 | as `select`, and the arguments have the expected values |
| `chain` | 4 | the first call is right and, after a canned result, the second call is right |
| `decline` | 8 | the model answers in text and calls no tool (two tasks also accept `suggest_tools`) |

Without `--assist` all 14 tools are offered on every task, with temperature 0 and a fixed seed, one attempt per step and no repair. A call
written as JSON text counts (as in the gateway) and is reported as `text_calls`. The score is the model on its own; the
gateway's shortlist, argument clean-up and refusals with hints come on top in a real agent run.

No tool is ever run: the "results" in chain tasks are fixed text from the task file.

## First real results (PC, host Ollama 0.40.16, task set version 1, plain mode, 2026-11-11)

| Model | Total | select | args | chain | decline | Calls written as text | Median per task |
|---|---|---|---|---|---|---|---|
| `qwen2.5:3b` | 20/30 (66.7%) | 9/10 | 5/8 | 1/4 | 5/8 | 0 | 0.19 s |
| `qwen2.5-coder:7b` | 29/30 (96.7%) | 10/10 | 8/8 | 3/4 | 8/8 | 23 | 0.24 s |
| `qwen2.5:14b` | 28/30 (93.3%) | 9/10 | 8/8 | 3/4 | 8/8 | 0 | 6.16 s |

What they showed: the 3B model is weakest at two-step chains and at not calling a tool; the 7B coder model writes
nearly every call as JSON text, which the gateway reads as a call; two of three models answered "which files have I
changed but not committed" with `git_diff`, so version 2 of the task set accepts it.

With and without the helpers (PC, task set version 2, main d195067, 2026-11-11):

| Model | Plain | `--assist` | Change |
|---|---|---|---|
| `llama3.2:1b` | 7/30 (23.3%) | 9/30 (30.0%) | +7 points; still mostly schema misses and calling a tool when it should not |
| `qwen2.5:3b` | 22/30 (73.3%) | 27/30 (90.0%) | +17 points: select 8 to 10, args 6 to 7, decline 5 to 7 of their totals |
| `qwen2.5-coder:7b` | 29/30 (96.7%) | 30/30 (100%) | +3 points |

So the shortlist and the examples are worth most for a 3B model, which they bring close to a 14B model without them
(93.3%), at about a tenth of the time per task. A 1B model stays unusable for tool work.

On Windows, do not redirect the output to a file named after the model: a `:` in a file name makes an NTFS alternate
stream. Use a name such as `sc-3b.log`.

## Output and exit codes

One line per task (`ok` or `FAIL`, seconds, reason), then a table per kind and the total, plus how many calls were
written as text, how many had arguments that do not fit the schema, and the median seconds per task.

| Exit code | Meaning |
|---|---|
| 0 | Finished, total at or above `--min-score` |
| 1 | Finished, total below `--min-score` |
| 2 | Bad arguments, bad task file, or Ollama not reachable / answered an error |

Environment variables: none are read.

## Security

- The model's output is untrusted: it is parsed as JSON and compared, never run, saved or used as a path. Failure
  reasons name only tools from the task file, never free model text (OWASP LLM01, LLM05).
- URL scheme and shape are checked, credentials in the URL are refused, redirects are not followed (CWE-918), the model
  name is pattern-checked (CWE-20), answers are capped at 1 MiB and every call has a timeout (CWE-400).
- No third-party packages.

## Examples

```
# A local Ollama on the default port
python scripts/toolcall_scorecard.py --model qwen2.5:3b

# The bundled Ollama (deploy/compose.ollama.yml + compose.ollama-port.yml), as a gate
python scripts/toolcall_scorecard.py --model qwen2.5-coder:7b --ollama-url http://127.0.0.1:11500 --min-score 70

# Only the "do not call a tool" tasks, as JSON
python scripts/toolcall_scorecard.py --model llama3.2:1b --only decline --json
# Advanced: score two models into the gateway's admission-gate file
python scripts/toolcall_scorecard.py --model qwen2.5-coder:7b --save-score /etc/p2p-ai/tool-scores.json
python scripts/toolcall_scorecard.py --model llama3.2:1b --save-score /etc/p2p-ai/tool-scores.json
```

Tests: `python -m unittest scripts/test_toolcall_scorecard.py` (fake Ollama; no model needed).

## Limits

- 30 tasks are a smoke measure, not a benchmark; compare models with each other, not with published numbers.
- It talks to Ollama directly, so it does not measure the node, the gateway or approvals.
- The score is printed, not yet stored with the model or shown in the gateway (planned).
