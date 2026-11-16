# Notes for 2026-11-15_222418Z_load_97e3ba6

## 2026-11-15 22:41 UTC

Finding: node-b served 46 requests before the delay, 2 during it (7 and 8 s) and 0 of 88 after it: the same stale start-latency penalty as in 2026-11-15_222042Z_load_97e3ba6. Fixed in 967e637; rerun 2026-11-15_223627Z_load_967e637: 35 of 88 after the delay.
