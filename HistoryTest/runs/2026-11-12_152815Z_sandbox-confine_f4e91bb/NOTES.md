# Notes for 2026-11-12_152815Z_sandbox-confine_f4e91bb

## 2026-11-12 15:29 UTC

go vet (also -tags e2e), windows/darwin cross-builds, 4 new Confine tests PASS, sandbox+node suites OK, and the whole sandbox suite again with every runner confined (P2P_SANDBOX_TEST_CONFINE=1) OK. Mutation checks done by hand: skipping landlock_restrict_self or allowing writes beneath / fails 3 Confine tests.
