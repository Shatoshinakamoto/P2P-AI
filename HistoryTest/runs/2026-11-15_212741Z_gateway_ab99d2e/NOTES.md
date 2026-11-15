# Notes for 2026-11-15_212741Z_gateway_ab99d2e

## 2026-11-15 21:28 UTC

Expected failure: this run is a mutation check with the old rule restored on purpose (uncommitted, reverted right after with git checkout). Both new tests failed as they should; the end-to-end one shows the real symptom, a 502 'node error 503' after the gateway refused the job on the node's behalf.
