# Notes for 2026-11-15_190542Z_load_183eb73

## 2026-11-15 19:15 UTC

Against the stricter bar in 'What was tested' this run misses: 2 errors (HTTP 502 after 7.3 s, node=compose-node-b, node_attempts=1), the same two requests as in 2026-11-15_185143Z_load_15458df, which then failed over to node-a; this time node-a had no room (job limits), so the gateway had no second node and answered 502. Commit 183eb73 (failing requests still resolving when the breaker opens) did not change the 7.3 s. Cause still open (see the note on the earlier run).

## 2026-11-15 19:15 UTC

As on the earlier run, the gateway giving up on node-b at its heartbeat timeout is inferred from the timing, not logged.
