# Notes for 2026-11-15_205946Z_load_e96a2d4

## 2026-11-15 21:07 UTC

Against the stricter bar in 'What was tested' this run misses: the two requests sent to node-b after the disconnect still waited 30 s. The gateway never logged 'did not acknowledge': node-b's held heartbeat had ended normally just after the disconnect, the answer went nowhere, and the job queued afterwards was never carried to the node, so the delivery-based timeout of e96a2d4 did not apply. Fixed in a89ef66 (a node that asked to be held and does not heartbeat again within the acknowledgement timeout plus its hold counts as gone); see the next partition runs.
