# Notes for 2026-11-15_201455Z_load_4fc3c25

## 2026-11-15 20:28 UTC

The p95 of 63 ms in the outage windows (60-120 s; 13 ms outside them) came from the gateway's failover wait: the access log shows 47 requests with failover_wait=node_found failover_wait_ms=50, one flat 50 ms re-plan pause each, although node-a freed its slot after one short job. Fixed in 23c9807 (pause from 5 ms doubling to 50 ms); rerun 2026-11-15_202308Z_load_23c9807: outage p95 28 ms, waits averaging 15 ms.
