# Notes for 2026-11-17_071002Z_node-go_b9edb73

## 2026-11-17 07:10 UTC

Failed at the first step: gofmt -l lists internal/reach/relay_test.go, a file already on main (NAT traversal work) that this change does not touch; bash -c gave no output because the listing was inside $(...). No test ran. Re-run with gofmt limited to the files this change touches: see the next node-go run.
