| Measure | A: peer-node + gateway (today) | B: all-in-one node + gateway | C: all-in-one, own gateway |
|---|---|---|---|
| setup time (s) | 10.1 | 7.7 | 14.4 |
| node attached after measuring started (s) | 0.0 | 0.0 | 0.01 |
| model listed (s) | 0.01 | 0.01 | 0.01 |
| sequential chat p50 / p95 (ms, n=20) | 5012.6 / 5019.1 | 5013.2 / 5023.9 | 5012.5 / 5033.4 |
| sequential errors | {} | {} | {} |
| concurrent ok requests/s (8 threads, one key each, 20 s) | 1.17 | 1.21 | 1.49 |
| concurrent p50 / p95 (ms) | 5546.9 / 5558.4 | 5545.1 / 5574.9 | 5045.7 / 5057.3 |
| concurrent errors | {"200_no_text": 6, "429": 1} | {"200_no_text": 5, "429": 2} | {"200_no_text": 1, "503": 1} |
| code job p50 / p95 (ms, n=5) | 5011.9 / 5018.0 | 5007.5 / 5024.7 | 5013.3 / 5028.2 |
| containers | 4 | 4 | 4 |
| memory in use (MiB) | 50.4 | 50.5 | 60.7 |
| published ports | 2 | 2 | 2 |
| node networks isolated | backend isolated, gateway_egress NOT_ISOLATED | backend isolated, gateway_egress NOT_ISOLATED, gw_internal isolated | backend isolated, gw_internal isolated |

Every layout's Go node fetches work in its heartbeat answer, every P2P_NODE_HEARTBEAT_S (5 s), so a job waits for the next heartbeat: with one request at a time that is close to 5 s each, whatever the layout.

A and B use one separate gateway (deploy/gateway, approval on); C runs its own. All use the mock Ollama, so the times are the plumbing, not a model. Containers and memory include the gateway. A and B count the shared gateway; for A and B the gateway's sandbox exec setting is admin, as with C's --dev-tools.
