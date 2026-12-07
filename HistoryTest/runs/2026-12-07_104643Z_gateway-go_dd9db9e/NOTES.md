# Notes for 2026-12-07_104643Z_gateway-go_dd9db9e

## 2026-12-07 10:52 UTC

Failure is TestNexusCouncilRoute only: it searched the response for the bare letters c1 (node name), which the random 64-hex receipt digest contains about 1 run in 5 (4/20 failed in a 20x re-run). Not related to the restored files. Test fixed (quoted JSON value) in the next commit; passing run 2026-12-07_104948Z_gateway-go_d78009c.
