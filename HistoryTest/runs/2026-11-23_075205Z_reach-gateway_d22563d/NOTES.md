# Notes for 2026-11-23_075205Z_reach-gateway_d22563d

## 2026-11-23 07:52 UTC

How 212 passed is counted: 64 Go test functions (reach and p2preach, one log) + 7 reputation tests + 9 desktop tests + 131 e2e checks + the gateway package as 1 (go test without -v prints only its total). The gateway tests inside the package all passed (rc=0).
