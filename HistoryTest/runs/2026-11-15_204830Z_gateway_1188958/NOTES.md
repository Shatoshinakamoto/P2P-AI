# Notes for 2026-11-15_204830Z_gateway_1188958

## 2026-11-15 21:17 UTC

The one failure, TestFailoverWaitsForAFullNodeAfterAFault (502 instead of 200), was a real race in the failover wait's re-plan (PR 500): it read the ready list and then the full list in two registry calls, so a node freed in between was in neither and the wait ended at once. It passed 6 of 6 alone. Fixed in e96a2d4 (full list first, and a 'nothing to wait for' result confirmed by a second sample); stress run 2026-11-15_205202Z_gateway_e96a2d4: 120 of 120 under load.
