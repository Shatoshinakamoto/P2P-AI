# Notes for 2026-11-15_185143Z_load_15458df

## 2026-11-15 19:15 UTC

Against the stricter bar in 'What was tested' this run misses: two requests took 7.3 s (node=compose-node, node_attempts=2: node-b did not answer the command, the gateway marked it offline after its heartbeat timeout and node-a served them). The harness thresholds (error rate, recovery) pass, hence the recorded verdict. Go, Rust, C++ and Python nodes stayed at about 3.4 s in the same run. Analysis: run natively with a 1 s failing lookup the TypeScript node refuses the job 3 ms after its breaker opens, so the 7.3 s is node-b's heartbeat loop going quiet for about 9 s after the kill; the TypeScript node logs nothing there, so the cause is still open. See 2026-11-15_190542Z_load_183eb73.

## 2026-11-15 19:15 UTC

Correction to the note above: that the gateway gave up on node-b at its heartbeat timeout is inferred from the timing (node_attach.go waits for an acknowledgement at most min(job timeout, heartbeat timeout) and checks liveness every second); the gateway log does not say whether it hit 'node timeout' or 'node offline'.
