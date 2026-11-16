# Notes for 2026-11-15_185913Z_load_15458df

## 2026-11-15 19:15 UTC

Against the stricter bar in 'What was tested' this run misses on errors: 1 request answered 502 after 3.35 s (node=compose-node-b, node_attempts=1): the first failed backend lookup on node-b, after which the gateway had no other node with room, so it answered 502 instead of failing over. Worst latency 3.4 s meets the bar. The 502 is gateway behaviour when every other node is at its job limit, recorded as an open finding in docs/commands/load-test.md.
