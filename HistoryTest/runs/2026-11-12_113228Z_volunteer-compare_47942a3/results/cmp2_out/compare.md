| Measure | A: peer-node + gateway (today) | B: all-in-one node + gateway | C: all-in-one, own gateway |
|---|---|---|---|
| setup time (s) | 10.3 | 7.5 | 14.4 |
| node attached after measuring started (s) | 0.0 | 0.0 | 0.01 |
| model listed (s) | 0.01 | 0.01 | 0.01 |
| sequential chat p50 / p95 (ms, n=20) | - / - | 9.1 / 11.1 | 9.2 / 10.9 |
| sequential errors | {"429": 10, "503": 10} | {"429": 13} | {"429": 13} |
| concurrent ok requests/s (8 threads, one key each, 20 s) | 0.0 | 1.63 | 3.48 |
| concurrent p50 / p95 (ms) | - / - | 17.9 / 36.5 | 15.8 / 35.0 |
| concurrent errors | {"429": 348, "503": 420} | {"429": 77, "502": 6} | {"429": 425, "503": 335} |
| code job p50 / p95 (ms, n=5) | 30.0 / 31.0 | 32.2 / 34.7 | 33.8 / 51.6 |
| containers | 4 | 4 | 4 |
| memory in use (MiB) | 51.2 | 51.5 | 61.3 |
| published ports | 2 | 2 | 2 |
| node networks isolated | backend isolated, gateway_egress NOT_ISOLATED | backend isolated, gateway_egress NOT_ISOLATED, gw_internal isolated | backend isolated, gw_internal isolated |

Every layout's Go node fetches work in its heartbeat answer, every P2P_NODE_HEARTBEAT_S (5 s), so a job waits for the next heartbeat: with one request at a time that is close to 5 s each, whatever the layout.

A and B use one separate gateway (deploy/gateway, approval on); C runs its own. All use the mock Ollama, so the times are the plumbing, not a model. Containers and memory include the gateway. A and B count the shared gateway; for A and B the gateway's sandbox exec setting is admin, as with C's --dev-tools.
