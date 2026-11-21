# Notes for 2026-11-21_173627Z_container-engine_003c9ed

## 2026-11-21 17:37 UTC

The 1 failure (test_repository_dockerfiles_pass) is the 2 violations already on main before this change: deploy/Dockerfile.netem D2 and deploy/Dockerfile.punch-test D3. The new D9 rule adds none. All other tests pass (206 passed, 6 skipped). Verdict for this change: pass, with that pre-existing failure.
