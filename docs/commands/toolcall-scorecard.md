# scripts/toolcall_scorecard.py

Measures how well one Ollama model calls the project's tools: 30 fixed tasks, a score per kind of task and in total.
Added 2026-11-11 at the maintainer's request (Pheonix), item 7 of
[../features/tool-capability-plan.md](../features/tool-capability-plan.md). Needs Python 3.9+ (standard library only)
and a reachable Ollama with the model pulled. No root, no Docker.

```
python scripts/toolcall_scorecard.py --model TAG [--ollama-url URL] [--tasks FILE] [--only KIND]... [--min-score N] [--timeout S] [--num-predict N] [--json]
```

| Flag | Default | Allowed | What it does |
|---|---|---|---|
| `--model` | required | an Ollama tag such as `qwen2.5:3b` (letters, digits, `. _ / - :`) | The model to score. |
| `--ollama-url` | `http://127.0.0.1:11434` | `http://` or `https://`, a host, no `user:password@` | Base URL of the Ollama. For the bundled Ollama add `deploy/compose.ollama-port.yml` and use `http://127.0.0.1:11500`. **Security:** the tasks (no project data) are sent to this address; point it only at an Ollama you run. Plain `http` is for loopback. Redirects are refused. |
| `--tasks` | `deploy/toolcall-tasks.json` | a file of at most 1 MiB | The task file ([../files/toolcall-tasks.md](../files/toolcall-tasks.md)). |
| `--only` | all kinds | `select`, `args`, `chain`, `decline`; may be repeated | Run only these kinds. |
| `--min-score` | 0 | 0-100 | Exit 1 when the total percent is lower. Use it as a gate in a batch. |
| `--timeout` | 120 | 1-3600 | Seconds per model call. |
| `--num-predict` | 256 | 16-4096 | Most tokens per answer. |
| `--json` | off | | Print the report as JSON (`object: toolcall.scorecard`, `score`, `tasks`). |

## What is measured

| Kind | Tasks | A task passes when |
|---|---|---|
| `select` | 10 | the first call names the expected tool and its arguments fit the schema |
| `args` | 8 | as `select`, and the arguments have the expected values |
| `chain` | 4 | the first call is right and, after a canned result, the second call is right |
| `decline` | 8 | the model answers in text and calls no tool (two tasks also accept `suggest_tools`) |

All 14 tools are offered on every task, with temperature 0 and a fixed seed, one attempt per step and no repair. A call
written as JSON text counts (as in the gateway) and is reported as `text_calls`. The score is the model on its own; the
gateway's shortlist, argument clean-up and refusals with hints come on top in a real agent run.

No tool is ever run: the "results" in chain tasks are fixed text from the task file.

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
```

Tests: `python -m unittest scripts/test_toolcall_scorecard.py` (fake Ollama; no model needed).

## Limits

- 30 tasks are a smoke measure, not a benchmark; compare models with each other, not with published numbers.
- It talks to Ollama directly, so it does not measure the node, the gateway or approvals.
- The score is printed, not yet stored with the model or shown in the gateway (planned).
