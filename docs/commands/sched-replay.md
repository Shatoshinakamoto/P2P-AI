# `sched-replay`

**Purpose:** EV-1 offline replay of a recorded request trace against a scheduler-weights vector. Prints p50/p95
latency, p50/p95 queue wait, utilisation and a fairness index. Proposal input only: nothing is applied to a gateway.

**Synopsis:** `go run ./cmd/sched-replay --trace FILE --weights FILE [--fleet FILE] [--baseline] [--json]`, run in
`P2P-AI-Gateways/Go`.

**Privileges:** none. Reads local files, no network, writes only stdout.

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `--trace` | path | required | JSONL trace, one request per line (see feature page) |
| `--weights` | path | required | JSON object with any of `affinity, headroom, queue, speed, health, latency` (0..1000); omitted keys keep today's constants (25, 10, 30, 25, 10, 20) |
| `--fleet` | path | built-in 3-node fleet | JSON `{"nodes":[{slots, prefill_tps, decode_tps, rtt_ms, load_ms, fail_rate}]}` |
| `--baseline` | bool | false | Also replay today's hand-set weights |
| `--json` | bool | false | JSON output (keys sorted, byte-identical on re-run) |

**Exit codes:** 0 report printed; 1 bad or oversized input (message gives a line number, never file content); 2 bad flags.
**Environment variables:** none.

**Examples**
```
sched-replay --trace shadow.jsonl --weights w.json
sched-replay --trace shadow.jsonl --weights w.json --fleet fleet.json --baseline --json
```
Feature page: [../features/sched-replay.md](../features/sched-replay.md).
