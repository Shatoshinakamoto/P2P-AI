# Notes for 2026-12-07_093653Z_gateway-connectors_60fd358

## 2026-12-07 09:36 UTC

Exit code 1 comes from 3 routes that were already undocumented on main before this change (/v1/node/foreman_test and /v1/probe, from other threads). The /v1/connectors routes from this change are documented and not in the missing list.

## 2026-12-07 09:37 UTC

Correction to the note above: the 3 missing routes are the ones listed as MISSING in logs/output.log. All of them are node routes from other work, and none of them is a /v1/connectors route.
