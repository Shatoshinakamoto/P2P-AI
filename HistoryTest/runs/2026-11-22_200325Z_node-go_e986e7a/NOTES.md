# Notes for 2026-11-22_200325Z_node-go_e986e7a

## 2026-11-22 20:07 UTC

The one failure is a data race in internal/reach (portMapper.release calls t.Logf after its test ended), a package this change does not touch. Two re-runs of go test -race ./internal/reach on the same commit passed; internal/node, the package this change touches, passed. Pre-existing intermittent test race, reported to the housekeeping thread.
