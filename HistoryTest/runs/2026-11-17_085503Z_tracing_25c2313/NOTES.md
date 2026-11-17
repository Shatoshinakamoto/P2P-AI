# Notes for 2026-11-17_085503Z_tracing_25c2313

## 2026-11-17 08:57 UTC

Test-setup fault, not a product fault: vet and every test passed (4 packages ok, 15 of 15 tracing tests); only the last step failed because the pinned govulncheck v1.1.4 is built with Go 1.24 and cannot load a Go 1.26 module. govulncheck is re-run with the current release in the next run.
