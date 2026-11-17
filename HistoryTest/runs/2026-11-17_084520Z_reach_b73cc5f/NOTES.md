# Notes for 2026-11-17_084520Z_reach_b73cc5f

## 2026-11-17 08:47 UTC

Verdict fail is correct: internal/node TestBackendBreakerFailsFastAndRecovers hit a data race (a test wrote the package variable breakerProbeEvery while a prober goroutine from TestLoadFallsBackOnlyOn400 read it). Pre-existing test code, not touched by phase 4; internal/reach and cmd/p2preach passed. The script stopped before govulncheck (set -e). Fixed in the next commit (atomic interval); see the following reach run.
