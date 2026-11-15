# `scripts/cpu_bench.py` — CPU inference benchmark

**Purpose.** Times one Ollama server on fixed, agent-sized prompts, with prompt reading (prefill) and answer writing (decode) measured separately, so a setting can be changed and compared on the exact same model the Autopilot eval rounds use (`qwen2.5-coder:7b`, ID `dae161e27b0e`). Added 2026-11-15 for the "Speed up CPU model and test runs" work, requested by Pheonix. TEST AND DEVELOPMENT TOOL ONLY: it is not shipped in an image or package.

**Synopsis.**

```
python3 scripts/cpu_bench.py [--url http://127.0.0.1:11434] [--model qwen2.5-coder:7b] [--label NAME]
                             [--prompt-chars 7000] [--gen 256] [--repeats 2] [--parallel 0]
                             [--options '{"num_thread": 12}'] [--timeout 900] [--out results.jsonl]
```

**Privileges.** None. It only talks HTTP to a local Ollama; run it as a normal user.

## What it does

1. A short warm call loads the model with the chosen options, so the timed calls measure inference only.
2. `--repeats` cold calls: a fixed prompt of about `--prompt-chars` characters (about 2,000 tokens at the default; instructions, a tool list, Python source and two tests) that ends by asking for a whole-file rewrite, the most common long answer in eval rounds. Temperature 0, seed 1, `num_predict` = `--gen`.
3. One prefix call: the last cold conversation plus the answer and one tool-result turn, the shape of an agent loop. A small `prompt_eval_count` here means Ollama reused its KV cache.
4. With `--parallel N`: N different prompts at once, and the aggregate decode rate (start the server with `OLLAMA_NUM_PARALLEL>=N`).

Each call prints one line and, with `--out`, appends one JSON object: Ollama's `prompt_eval_count`, `prompt_eval_duration`, `eval_count`, `eval_duration`, `load_duration`, `total_duration` (nanoseconds), plus `prefill_tps`, `decode_tps`, `wall_s`, `label`, `kind` (`warm`, `cold`, `prefix`, `parN`, `parN-aggregate`), `model` and `options`. The model's answer text is never printed or written.

## Options

| Flag | Type | Default | Allowed | Effect |
| --- | --- | --- | --- | --- |
| `--url` | URL | `http://127.0.0.1:11434` | `http://` on `127.0.0.1`, `::1`, another loopback address or `localhost`; no credentials, query or fragment | The Ollama server to time |
| `--model` | string | `qwen2.5-coder:7b` | any installed model | Model to time. Keep the eval model for comparable numbers |
| `--label` | string | `run` | any | Name of the configuration in the output |
| `--prompt-chars` | int | 7000 | 200 to 200000 | Prompt length in characters (about 3.5 characters per token) |
| `--gen` | int | 256 | 1 to 4096 | Tokens to generate per timed call |
| `--repeats` | int | 2 | 1 to 10 | Cold calls (each with a different first line) |
| `--parallel` | int | 0 | 0 to 8 | Also run N calls at once (0 = off) |
| `--options` | JSON object | `{}` | keys `num_thread` (1-256), `num_ctx` (512-131072), `num_batch` (1-8192), `num_gpu` (0-999); integers only | Ollama request options. Changing `num_thread`, `num_ctx` or `num_batch` reloads the model. `num_gpu` 0 forces CPU on a host with a GPU |
| `--timeout` | seconds | 900 | > 0 | Per-call timeout |
| `--out` | path | none | writable file | Append JSON lines here |

Server-side settings (flash attention, KV cache type, parallel slots, threads by default) are environment variables of the Ollama server, not of this script. Set them when you start the server, for example `docker run -e OLLAMA_FLASH_ATTENTION=1 -e OLLAMA_KV_CACHE_TYPE=q8_0 ...` ([Ollama FAQ](https://github.com/ollama/ollama/blob/main/docs/faq.md)).

## Security

- Loopback only: any other host, `https`, credentials in the URL, a query or a fragment is refused with exit 2, so the tool cannot be pointed at another machine (CWE-918, CWE-319).
- `--options` is an allow-list of four tuning keys with bounded integers (CWE-20); memory-mapping, GPU selection and other host options are refused.
- Answers are read with a 4 MiB cap (CWE-400); only numbers are kept; no secrets are used.
- Errors print one short line without a traceback (CWE-209).

## Environment variables, exit codes

Reads no environment variables. Exit 0: every call succeeded. Exit 1: a call failed (results so far are still written). Exit 2: a bad argument.

## Examples

```
# Basic: time the host Ollama with defaults.
python3 scripts/cpu_bench.py --label host-default

# CPU only on a GPU host, 12 threads, results kept for HistoryTest.
python3 scripts/cpu_bench.py --label native-cpu-12 --options '{"num_gpu": 0, "num_thread": 12}' --out cb.jsonl

# Two parallel slots (server started with OLLAMA_NUM_PARALLEL=2) on a container port.
python3 scripts/cpu_bench.py --url http://127.0.0.1:11500 --label par2 --repeats 1 --parallel 2 --out cb.jsonl
```

The PC batch used for round 1 is `run-cpu-bench1.ps1` (copy in the HistoryTest run's `artifacts/`): one Ollama container per server setting from the eval image `p2p-ai/ollama:dev`, port bound to 127.0.0.1, `--cap-drop ALL`, `no-new-privileges`, read-only root.

## Troubleshooting

- `error: call failed: URLError` — the server is not up or the port is wrong; check `curl http://127.0.0.1:11434/api/version`.
- `load=` is large on the first timed call — the options changed and the model reloaded; the warm call should absorb this, so repeat the run if it persists.
- Decode numbers vary by 5 to 10% between runs on a busy PC: close other heavy programs and compare medians.

## Tests

`python3 scripts/test_cpu_bench.py` (malicious URLs and options, the full call sequence against a local fake server, exit codes). Results: see the HistoryTest runs linked from [features/cpu-speedups.md](../features/cpu-speedups.md).
