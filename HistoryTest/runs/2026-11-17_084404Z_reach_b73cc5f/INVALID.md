# This run is marked INVALID: 2026-11-17_084404Z_reach_b73cc5f

## 2026-11-17 08:45 UTC

Reason: The recorder saw exit code 0 only because the command piped go test into grep and govulncheck into tail without pipefail. The log shows a race-detector failure in internal/node TestBackendBreakerFailsFastAndRecovers (code not touched by this change; 0 races in 3 isolated reruns) and govulncheck missing from PATH. internal/reach and cmd/p2preach passed. Superseded by the next reach run with pipefail.

The files of the run are kept as they were recorded.
