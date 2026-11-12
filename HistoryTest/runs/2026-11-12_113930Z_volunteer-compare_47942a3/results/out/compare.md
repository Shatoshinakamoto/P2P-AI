| Measure | A: peer-node + gateway (today) |
|---|---|
| setup time (s) | 10.1 |
| node attached after measuring started (s) | 0.0 |
| model listed (s) | 0.01 |
| sequential chat p50 / p95 (ms, n=20) | 9.6 / 10.7 |
| sequential errors | {"429": 13} |
| concurrent ok requests/s (8 threads, one key each, 20 s) | 3.44 |
| concurrent p50 / p95 (ms) | 16.6 / 31.1 |
| concurrent errors | {"429": 427, "503": 333} |
| code job p50 / p95 (ms, n=5) | 29.4 / 31.0 |
| containers | 4 |
| memory in use (MiB) | 51.4 |
| published ports | 2 |
| node networks isolated | backend isolated, gateway_egress NOT_ISOLATED |

Every layout's Go node fetches work in its heartbeat answer, every P2P_NODE_HEARTBEAT_S (5 s), so a job waits for the next heartbeat: with one request at a time that is close to 5 s each, whatever the layout.

A and B use one separate gateway (deploy/gateway, approval on); C runs its own. All use the mock Ollama, so the times are the plumbing, not a model. Containers and memory include the gateway. A and B count the shared gateway; for A and B the gateway's sandbox exec setting is admin, as with C's --dev-tools.
