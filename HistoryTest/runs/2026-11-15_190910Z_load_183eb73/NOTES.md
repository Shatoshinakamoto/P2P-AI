# Notes for 2026-11-15_190910Z_load_183eb73

## 2026-11-15 19:15 UTC

Against the stricter bar in 'What was tested' this run misses on errors: 1 request answered 502 after 3.36 s (node=compose-node-b, node_attempts=1), the same pattern as the C++ run 2026-11-15_185913Z_load_15458df: no other node had room, so the gateway did not fail over. Worst latency 3.4 s meets the bar. First chaos run of the Python node's breaker (merged in #498 with unit tests only).
