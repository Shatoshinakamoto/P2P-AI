# This run is marked INVALID: 2026-11-12_145625Z_compose-broker_4fbdeb6

## 2026-11-12 14:58 UTC

Reason: The one FAIL is a fault of the scratch script, not of the change: it read State.Health of p2p-node, which has no healthcheck in deploy/volunteer/compose.yml (docker inspect: map has no entry for key Health). Every other check passed (broker settings, socket access, static check 56/0, running check 35/0). Repeated in the next compose-broker run with the node checked through its status page (registered) and its restart count.

The files of the run are kept as they were recorded.
