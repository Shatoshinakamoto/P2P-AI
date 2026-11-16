# Notes for 2026-11-16_164136Z_reach_a211f5d

## 2026-11-16 16:42 UTC

Analysis: every package touched by this change passed with -race (internal/reach, cmd/p2preach, internal/egress, cmd/p2pegress). The one failure is a data race inside the test code of internal/node, which this change does not touch: backend_breaker_test.go:18 writes a package variable while a goroutine left over from an earlier test (mocks_test.go:28) reads it in backend_breaker.go:64. Rerunning that test alone 20 times with -race passes, and the same package passed without -race in 2026-11-16_162323Z_reach_130cf66. Because of the && chain, govulncheck did not run here; it is recorded as its own run. Follow-up: make the breaker test not swap a package variable (a test-only fix).
