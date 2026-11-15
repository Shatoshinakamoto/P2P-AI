# Notes for 2026-11-15_213020Z_load_ab99d2e

## 2026-11-15 21:34 UTC

Against the bar in 'What was tested': 0 errors, no failover waits during the outage apart from one at the crash moment (the job in flight on node-b failing over, failover_wait_ms=0), outage p95 14.7 and 13.4 ms (was 28 ms): met. New: 2 requests answered 503 no_capacity (retryable, counted as expected refusals) at 21:32:08, 4 s after the kill, the moment node-b's breaker opened and its in-flight job moved to node-a: node-b was correctly out of the plan and node-a was at its job limit for an instant. Before the fix such requests met a refusal on node-b and the failover wait rescued them. Whether a full network should queue requests briefly instead of answering 503 is an admission-policy decision, left open.
