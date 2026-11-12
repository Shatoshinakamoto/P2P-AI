# Notes for 2026-11-12_192120Z_gateway-windows-routing_cfa31a1

## 2026-11-12 19:25 UTC

Harness fault, not a product fault: the one failed step ('new tests, verbose') used ${PIPESTATUS[0]} inside sh -c, which dash does not support (Bad substitution, exit 2). Its own log shows all five new tests --- PASS and 'ok'. Every other step passed, including all six mutations. Fixed by running that step in bash -c with pipefail; see the re-run on the same tree.
