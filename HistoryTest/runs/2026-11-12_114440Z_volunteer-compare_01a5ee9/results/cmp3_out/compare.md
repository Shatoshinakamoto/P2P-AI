| Measure | A: peer-node + gateway (today) | B: all-in-one node + gateway | C: all-in-one, own gateway |
|---|---|---|---|
| setup time (s) | 10.0 | 8.0 | 14.5 |
| node attached after measuring started (s) | 0.0 | 0.0 | 0.01 |
| model listed (s) | 0.01 | 0.01 | 0.01 |
| sequential chat p50 / p95 (ms, n=20) | 11.5 / 15.9 | 11.2 / 14.2 | 11.4 / 14.6 |
| sequential errors | {} | {} | {} |
| concurrent ok requests/s (8 threads, one key each, 20 s) | 3.03 | 1.43 | 3.03 |
| concurrent p50 / p95 (ms) | 38.7 / 47.2 | 31.4 / 36.0 | 42.5 / 51.0 |
| concurrent errors | {"429 rate_limit_exceeded": 383, "503 no_capacity": 377} | {"429 rate_limit_exceeded": 8, "502 upstream_error": 6} | {"429 rate_limit_exceeded": 375, "503 no_capacity": 377} |
| code job p50 / p95 (ms, n=5) | 30.8 / 33.2 | 26.0 / 32.8 | 27.4 / 29.9 |
| containers | 4 | 4 | 4 |
| memory in use (MiB) | 52.2 | 51.7 | 62.2 |
| published ports | 2 | 2 | 2 |
| node networks isolated | backend isolated, gateway_egress NOT_ISOLATED | backend isolated, gateway_egress NOT_ISOLATED, gw_internal isolated | backend isolated, gw_internal isolated |

The Go node asks the gateway to hold its heartbeat until work arrives (instant pickup, NODE-SPEC 3), so a job starts within milliseconds; a node or gateway without it waits for the next heartbeat (P2P_NODE_HEARTBEAT_S, 5 s). Sequential chats start at most every 250 ms, under the per-key limit.

Error labels carry the gateway's error code. rate_limit_exceeded is the per-key limit (5 a second, burst 10) or the per-IP limit (20 a second, all client threads share one address); no_capacity means the node refused for its own limits (60 jobs a minute, 2 at a time, by default). Those are the safety limits working (CWE-770), not faults; upstream_error, data_loss and 200_no_text are faults.

A and B use one separate gateway (deploy/gateway, approval on); C runs its own. All use the mock Ollama, so the times are the plumbing, not a model. Containers and memory include the gateway. A and B count the shared gateway; for A and B the gateway's sandbox exec setting is admin, as with C's --dev-tools.
