# `scripts/volunteer_compare.sh` and `scripts/volunteer_compare.py`

The comparison runs of the all-in-one volunteer design ([features/volunteer-all-in-one.md](../features/volunteer-all-in-one.md)):
today's layout against the new one, measured by the same code. Added 2026-11-12. For test machines only.

| Layout | What runs | Gateway |
|---|---|---|
| **A** (today) | `deploy/peer-node` through its `setup.sh` (Go node, mock Ollama via `compose.tls-test.yml`, base sandbox) | a separate `deploy/gateway` (TLS, node approval on) |
| **B** (new node) | `deploy/volunteer/setup.sh --gateway-url ... --gateway-on-lan` (all-in-one node in remote mode behind the gateway relay, mock Ollama, base sandbox; `--gateway-on-lan` because the test gateway is on the bridge's private address) | the same separate gateway |
| **C** (new stack) | `deploy/volunteer/setup.sh` (own gateway, mock Ollama, base sandbox, `--dev-tools`) | its own |

## Synopsis

```
scripts/volunteer_compare.sh --replace [--out DIR] [--layouts A,B,C] [--seq N] [--duration S]
python3 scripts/volunteer_compare.py --layout A|B|C --gateway https://HOST:PORT --ca CA.pem \
    --admin-key-file FILE --model NAME --out REPORT.json [--approve] [--seq N] [--seq-interval-ms MS]
    [--concurrency C] [--duration S] [--runs N] [--wait S]
```

Needs Linux Docker Engine (A and B publish the test gateway on the default bridge's address, which Docker Desktop
does not route), Compose 2.24+, python3, openssl, and the images already built: `p2p-ai/gateway:go`, `p2p-ai/node:go`,
`p2p-ai/node:dev`, `p2p-ai/sandbox:dev`, `p2p-ai/ollama-guard:dev`, `p2p-ai/ingress:dev`, `p2p-ai/egress:dev` (B's gateway relay) (`volunteer_stack_e2e.sh`
without `--no-build`, or the prebuild script in a HistoryTest run's `projects/input`). No root.

## Options of `volunteer_compare.sh`

| Option | Default | What it does | Security note |
|---|---|---|---|
| `--replace` | required | removes the `p2p-volunteer`, `p2p-peer-node` and `p2p-cmp-gw` projects and `deploy/volunteer`'s generated files | **destroys a real setup** |
| `--out DIR` | a new temporary folder | where `A.json`, `B.json`, `C.json`, `resources.json`, `isolation.json`, `relay.json`, `compare.md` and `logs/` go | reports and logs hold no secret; logs can hold private addresses, which the HistoryTest recorder blanks |
| `--layouts` | `A,B,C` | which layouts, in order | |
| `--seq N` | `20` | sequential chats per layout (0-999) | |
| `--duration S` | `20` | seconds of concurrent chats (0-999; the Python script caps at 600) | |

## Options of `volunteer_compare.py`

| Option | Type | Default | Allowed | What it does |
|---|---|---|---|---|
| `--layout` | string | required | `A`, `B`, `C` | label in the report |
| `--gateway` | URL | required | `https://host[:port]`, no path | the gateway API; the admin key is sent there |
| `--ca` | file | required | PEM | CA of the gateway under test; verification stays on |
| `--admin-key-file` | file | required | the admin key | read into memory only, never printed or written |
| `--model` | string | required | 1-128 of letters, digits, `._:-/` | the model to chat with |
| `--approve` | flag | off | | approve attached nodes that wait for approval |
| `--seq` | integer | `20` | 0-500 | sequential chats after three warm-ups |
| `--seq-interval-ms` | integer | `250` | 0-10000 | start sequential chats at most this often; 250 stays under the gateway's per-key limit (5 a second, burst 10), so a fast layout measures latency, not the limit; 0 sends them back to back |
| `--concurrency` | integer | `8` | 1-64 | client threads, one throwaway key each |
| `--duration` | integer | `20` | 0-600 | seconds of concurrent chats |
| `--runs` | integer | `0` | 0-100 | code jobs (`python3 -c print(1)`) through `/v1/runs` |
| `--wait` | integer | `180` | 1-900 | seconds to wait for attach and the model |
| `--out` | file | required | | the JSON report |

## What is measured

Per layout: setup time (wall clock of the layout's setup script, images prebuilt); seconds until a node is attached and
until the model is listed, counted from when measuring starts after setup; sequential chat latency (p50, p95, mean);
concurrent chats (successful requests per second, p50, p95, error labels such as `429 rate_limit_exceeded`,
`503 no_capacity` or `200_no_text`); code-job
latency; containers, memory in use and published ports of the layout's projects (`docker stats`, `docker inspect`); and
an isolation probe ([isolation-probe](isolation-probe.md)) on every network the node container joins.

For layouts B and A (A since 2026-11-12, when the separate peer node got the same gateway relay; its setup then passes
`--gateway-on-lan`, and the relay network is `p2p-peer-node_relay_internal`) it also asks the gateway relay for tunnels
from `relay_internal`, where the node sits: `CONNECT` to the
gateway's node address must answer 200, and `CONNECT` to the host's API port and SSH port, `1.1.1.1:443`,
`169.254.169.254:80` and an unlisted name must answer 403. `relay.json` keeps each answer; one wrong answer fails
the layout, and `compare.md` gets the row "gateway relay (only the gateway opens)".

To explain a failed measurement afterwards, `volunteer_compare.sh` keeps the last 2000 log lines of every container
of each layout in `logs/<layout><round>-<service>.log` (for example `logs/A1-p2p-node.log`) and the shared gateway's
in `logs/shared-gateway-gateway.log`, and `volunteer_compare.py` asks the gateway's scheduler
(`POST /v1/admin/scheduler/explain`, a dry run) why it skipped the node when a warm-up or sequential chat is refused
with `no_capacity`. Up to three trimmed answers go to the report as `no_capacity_explained` (names, states, numbers
and the gateway's fixed reason strings, each cut to 120 characters; never a key).

`isolation.json` keeps each network's verdict, the number of failed checks and their names (check, target, how it
failed), so a wanted way out (the public internet that a remote node needs to reach its gateway) can be told from an
unwanted one (the host or the LAN). When a chat answers 200 without assistant text, the layout's report keeps up to
three `no_text_samples`: the answer's top-level keys, `finish_reason`, the content's type and length and the time,
never the text itself.

An error label is the HTTP status followed by the gateway's error code (`error.code` of the answer). Only a code of
1-40 lower-case letters and underscores is kept, never the message, because the answer is untrusted (CWE-117, CWE-532).
The codes tell a safety limit from a fault: `rate_limit_exceeded` is the per-key limit (5 a second, burst 10) or the
gateway's per-IP limit (20 a second; every client thread shares one address), and `no_capacity` means the node refused
for its own limits (`rate_limit_per_min` 60 and `max_concurrent_jobs` 2 by default). Those are the limits working as
designed (CWE-770). `upstream_error`, `data_loss` and `200_no_text` are faults.

The mock Ollama answers at once, so the times are the plumbing (gateway, node, TLS, sockets, scheduling), not a model.
**Known effect:** before instant pickup (2026-11-12) the nodes fetched work in their heartbeat answer every
`P2P_NODE_HEARTBEAT_S` (5 s), so one request at a time waited close to 5 s in every layout. The Go node now asks the
gateway to hold its heartbeat until work arrives (NODE-SPEC section 3, "Instant pickup"), and a chat takes about 10 ms;
with that, concurrent throughput is set by the limits above, not by the plumbing.

## Security

The test gateway's secrets come from `openssl rand` into a private `mktemp` folder, reach the gateway as an env file and
the setup scripts as a token file (never arguments, CWE-214) and are deleted on exit (CWE-459). TLS is verified
everywhere with a test CA that has strict extensions and a pin (CWE-295). The test gateway publishes its ports on the
bridge address only. Throwaway user keys are limited to one model and deleted in a `finally` block (NIST AC-2). The
Python script caps threads, duration and counts (NIST SC-5) and reads answers with a 1 MiB cap (CWE-400).

## Output and exit codes

`volunteer_compare.sh` prints `PASS`/`FAIL` per layout setup, one summary line per layout, the isolation verdicts, the
`compare.md` table and `RESULT: pass|fail`. Exit 0 every layout measured, 1 a layout failed, 2 usage or a missing tool.
`volunteer_compare.py` exits 0 when measured (problems are in the report's `errors`), 1 when the layout never became
ready, 2 for a bad option or file.

## Examples

```bash
scripts/volunteer_compare.sh --replace                                  # all three, 20 chats, 20 s concurrent
scripts/volunteer_compare.sh --replace --layouts C --seq 50 --duration 60
python3 scripts/history_test.py run --area volunteer-compare --kind e2e --machine cloud --title "..." --what "..." \
    --how "..." --by "..." --branch-or-pr my-branch --cwd . --timeout 3600 \
    -- bash scripts/volunteer_compare.sh --replace --out /tmp/cmp
```

## Test evidence

- `HistoryTest/runs/2026-11-12_105803Z_volunteer-compare_b1c09bc`: all three layouts, 20 sequential chats, 20 s
  concurrent, 5 code jobs; results and findings in
  [features/volunteer-all-in-one.md](../features/volunteer-all-in-one.md) section 8.
- `HistoryTest/runs/2026-11-12_113228Z_volunteer-compare_47942a3`: with instant pickup; layout A's chats failed (cause
  not found, see its notes), B and C about 9 ms a chat.
- `HistoryTest/runs/2026-11-12_113930Z_volunteer-compare_47942a3`: layout A alone, with gateway and node logs: passed.
- The relay probe of layout B and the B node's networks after the gateway relay (2026-11-12): see
  [features/volunteer-all-in-one.md](../features/volunteer-all-in-one.md) section 8.
- `HistoryTest/runs/2026-11-12_123558Z_volunteer-compare_d722c95`: layout A three times in a row with container logs,
  every round clean (layout A's refusals did not come back; read its notes).
- Unit tests of the harness: `python3 -I scripts/test_volunteer_compare.py` (error labels, the code filter, the paced
  loop against a fake gateway with a per-key limit, the scheduler explanation);
  `HistoryTest/runs/2026-11-12_124019Z_volunteer-compare_78481ae`: 9 tests, pass.
