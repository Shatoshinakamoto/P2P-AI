# Notes for 2026-11-17_131215Z_decentralized-gateway_d971823

## 2026-11-17 13:13 UTC

gateway-core passed 64 of 64. decentralized/gateway failed to compile only because the test command did not build decentralized/protocol first (a file: dependency); the next run builds it, as the gateway's own tests expect.
