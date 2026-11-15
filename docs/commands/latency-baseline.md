# Latency baseline (`scripts/latency_baseline.py`, `docker-p2p --latency-baseline`)

## Purpose
Latency stage 0 ([../latency-roadmap.md](../latency-roadmap.md), MASTER-TODO section 11) measures before it tunes. This command is the measuring step: it sends a fixed set of chat requests to a gateway, one at a time, and summarises the gateway's six latency histograms ([../features/gateway-metrics.md](../features/gateway-metrics.md)) for exactly those requests. The numbers become the baseline that latency targets are set from. The first baseline, taken 2026-11-09 on the maintainer's PC with `llama3.2:1b` and each of the five node languages, and the targets set from it are recorded in [../latency-roadmap.md](../latency-roadmap.md).

It usually runs inside the Docker P2P test, against a real Ollama and a real node of any language:

```
python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang go --latency-baseline 20 --report baseline-go.json
```

It can also run by hand against any **test** gateway you hold the admin key for.

```mermaid
sequenceDiagram
  participant B as latency_baseline.py
  participant G as gateway
  participant N as node + Ollama
  B->>G: GET /metrics (metrics token): first reading
  B->>G: POST /v1/admin/keys (admin key): throwaway key, this model only
  loop N times
    B->>G: streamed /v1/chat/completions (throwaway key)
    G->>N: job
    N-->>G: tokens, completed (with Ollama's timings)
    G-->>B: SSE stream (client times first token and total)
    B->>G: non-streamed /v1/chat/completions
    G-->>B: answer (client times total)
  end
  B->>G: DELETE /v1/admin/keys/{id}
  B->>G: GET /metrics: second reading, minus the first
```

## Synopsis
```
python3 scripts/latency_baseline.py --gateway URL --model TAG [--requests N] [--timeout S] [--out FILE]
python  scripts/p2p.py docker-p2p [--model TAG] [--node-lang LANG] --latency-baseline N [--report FILE] [--logs DIR]
```

Privileges: none on the machine (no administrator or root). On the gateway it needs the admin key, only to create and delete one throwaway API key, and the metrics token, only for `GET /metrics`.

## Options (`scripts/latency_baseline.py`)
| Option | Type | Default | Allowed values | What it does |
|---|---|---|---|---|
| `--gateway` | URL | required | `https://host[:port]`, or `http://` on `127.0.0.1`, `localhost` or `::1`; no user info, query or fragment | Gateway base URL. **Security:** the admin key and the metrics token are sent there, so plain http to any other host is refused (CWE-319, CWE-918). |
| `--model` | Ollama tag | required | `[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}` | Model to request. The throwaway key is limited to it. |
| `--requests` | integer | `20` | 1-200 | Streamed requests, and as many non-streamed ones (2 × N in all). |
| `--timeout` | seconds | `300` | 1-3600 | Per request. |
| `--out` | file path | none | any writable path | Also write the numbers as JSON (format below). Holds numbers, the model name and cluster names only. |

`docker-p2p --latency-baseline N` (0 = off, the default; at most 200) runs the script after the smoke checks and the web smoke, before the negative checks, with `--gateway` set to the run's loopback ingress port and `--out` set to an owner-only temporary file that is removed afterwards. With `--report` the JSON becomes the report fact `latency_baseline` ([p2p-test-report.md](p2p-test-report.md)). Without the option the run's gateway keeps `/metrics` off, as before.

## Environment
| Variable | Required | What it is |
|---|---|---|
| `GATEWAY_ADMIN_KEY` | yes | Admin key of the gateway under test. Used only for `POST` and `DELETE /v1/admin/keys`. |
| `GATEWAY_METRICS_TOKEN` | yes | The gateway's metrics token. Used only for `GET /metrics`. |

**Security:** both are secrets and are read only from the environment, never from the command line (visible in process lists and saved in reports). The script never prints, logs or writes them. `docker-p2p` makes a new random metrics token for each run (`secrets.token_urlsafe(32)`), passes it to the gateway and the script through the environment only, and registers it with the report redactor, so a saved log or report shows `[redacted]` (CWE-532).

## What it measures
* **Client side:** for streamed requests the time to the first content (or tool-call) chunk and the total time; for non-streamed requests the total time. Reported as p50 and p95 (nearest rank).
* **Gateway side:** for each latency family and label set, the difference between the two readings (so earlier traffic does not count): sample count, mean, p50 and p95. p50 and p95 use the same bucket interpolation as Prometheus `histogram_quantile`, so they are as coarse as the buckets.

Prompts are fixed (two short prompts, alternating), with `max_tokens` 32 and `temperature` 0, so runs on different machines or commits compare like with like.

## Output
A table on stdout, for example (from a loopback run with the test-only mock Ollama, so the numbers mean nothing):

```
Latency baseline: 5 streamed + 5 non-streamed requests, model mock-model:1b
client measurement                                count       p50       p95
stream_ttft_seconds                                   5     1.005     1.011
stream_total_seconds                                  5     1.005     1.012
non_stream_total_seconds                              5     1.006     1.007
gateway histogram                                 count      mean       p50       p95  labels
generation_tokens_per_second                         10       500       350       485  cluster=edge
inference_dispatch_seconds                           10 0.0001137    0.0025   0.00475
node_first_chunk_seconds                              5     0.943     1.562     2.406  cluster=edge
node_load_seconds                                    10     0.002    0.0025   0.00475  cluster=edge
node_prompt_eval_seconds                             10     0.001    0.0025   0.00475  cluster=edge
time_to_first_token_seconds                           5    0.9432     1.562     2.406  cluster=edge
```

In that run the node polled every second (`heartbeat_interval_s` 1), which is most of the 1 s time to first token. The bucket interpolation is also visible: the mean time to first token is 0.94 s, but most samples sit just above 1 s, inside the wide (1, 2.5] s bucket, so interpolation puts p50 at 1.56 s. The client-side p50 (1.005 s) is the exact figure.

`--out` JSON:

| Key | Type | Meaning |
|---|---|---|
| `schema` | integer | `1` |
| `model`, `requests_each`, `max_tokens` | string, integers | What was sent. |
| `failed_requests` | integer | Requests that did not answer 200 (or a stream with no content). |
| `client` | object | `stream_ttft_seconds`, `stream_total_seconds`, `non_stream_total_seconds`, each `{p50, p95, count}`. |
| `gateway` | array | One row per family and label set: `family`, `labels` (for example `{"cluster": "edge"}`), `count`, `mean`, `p50`, `p95` (`null` when empty). |

## Exit codes
| Code | Meaning |
|---|---|
| 0 | Every request succeeded, and the dispatch, time-to-first-token, node-first-chunk and generation-speed histograms all gained samples. |
| 1 | A request failed, `/metrics` did not answer, the throwaway key could not be created, or one of those four histograms stayed empty (for example a node that does not forward Ollama's timings, NODE-SPEC 3.3). |
| 2 | A bad option, a refused URL, or a missing environment variable. |

The node-reported load and prompt-evaluation histograms are reported but not required, because Ollama may leave a timing out when it is 0.

## How it is secure
* Secrets only from the environment; never printed, logged or written (CWE-532).
* The target URL is allow-listed: https, or http on loopback only (CWE-319, CWE-918). https uses the default certificate and host-name checks.
* The throwaway key is limited to the one model and deleted in a `finally` block, so it never outlives the run (NIST AC-2, AC-6).
* Gateway answers are untrusted: every read is size-capped (4 MiB for `/metrics`, 1 MiB otherwise; CWE-400), and the metrics text is parsed with a strict pattern for the six latency families only, with no escapes in label values (CWE-20). Only numbers, the model name and cluster names reach the output.
* Requests are sequential, so the tool cannot load a gateway beyond one request at a time.

## Examples
```
# Basic: the Docker P2P test with a baseline of 20 + 20 requests and a JSON report.
python scripts/p2p.py docker-p2p --model llama3.2:1b --latency-baseline 20 --report baseline-python.json

# Every node language, one report each (PowerShell).
foreach ($l in "python","go","rust","typescript","cpp") { python scripts/p2p.py docker-p2p --node-lang $l --latency-baseline 20 --report "baseline-$l.json" }

# By hand against a test gateway on this machine (Bash). Read the secrets without echoing them.
read -rs GATEWAY_ADMIN_KEY; read -rs GATEWAY_METRICS_TOKEN; export GATEWAY_ADMIN_KEY GATEWAY_METRICS_TOKEN
python3 scripts/latency_baseline.py --gateway http://127.0.0.1:8080 --model llama3.2:1b --requests 10 --out baseline.json
```

## Dependencies
Python standard library only. No CVE check is needed for third-party code.

## Limitations
* It measures one request at a time. It is a baseline, not a load test; concurrency and queueing need a separate test (latency roadmap stage 1).
* The gateway's histograms are per replica. Point it at one replica.
* With a real model on a CPU, the numbers depend on the machine; record the hardware with them (`docker-p2p --report` does).
* With a gateway or node without instant pickup (NODE-SPEC 4; every node and the Go gateway have it since 2026-11-15), the time to first token of attached nodes includes the wait for the node's next poll (`heartbeat_interval_s`) ([../../P2P-AI-Nodes/docs/FEATURES.md](../../P2P-AI-Nodes/docs/FEATURES.md), Latency).

## Troubleshooting
| Symptom | Cause and fix |
|---|---|
| `GET /metrics answered 404` | The gateway has no `GATEWAY_METRICS_TOKEN`. With `docker-p2p` this cannot happen; by hand, set it on the gateway. |
| `GET /metrics answered 401` | Wrong metrics token (or an API key was given instead). |
| `could not create the throwaway API key` | Wrong admin key, or the admin routes are off on that listener. |
| Exit 1 with `no samples in: p2p_gateway_generation_tokens_per_second` | The node does not forward Ollama's timings (a node built before NODE-SPEC 3.3 added them), or the backend reported none. |
| Exit 1 with failed requests | The model is not loaded or the node is offline; check the gateway and node logs. |
