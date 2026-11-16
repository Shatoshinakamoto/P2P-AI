# Notes for 2026-11-15_222042Z_load_97e3ba6

## 2026-11-15 22:41 UTC

Finding: per the gateway log, node-b served 46 requests before the delay, 2 during it (3 and 4 s) and 1 of 88 in the minute after it ended: its slow start-latency average was only refreshed by new jobs, and it got none. Fixed in 967e637 (the penalty fades with a 10 s half-life); rerun 2026-11-15_223242Z_load_967e637: 21 of 87 after the delay.
