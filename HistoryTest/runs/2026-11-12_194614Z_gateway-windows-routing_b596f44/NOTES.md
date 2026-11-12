# Notes for 2026-11-12_194614Z_gateway-windows-routing_b596f44

## 2026-11-12 19:53 UTC

Two corrections. (1) Commit b596f44 was a local commit on top of PR #451; after #451 merged, the same change was applied to main as d8058fbf, so this run's commit is not on GitHub. (2) One mutation result is invalid: 'sync body allow-list dropped' replaced 'if k != "os" {' with 'if false {', which leaves k unused, so the mutant did not build; the harness counted the failed build as a caught mutant (its line lists no failed test). The other 14 mutations name the test that failed. The harness now counts a mutation only when a named test fails, the mutation keeps k in use, and the checks were run again on d8058fbf; see the next gateway-windows-routing run.

## 2026-11-12 19:58 UTC

Correction to the how text: the harness has fourteen mutations, not fifteen; the log lists all fourteen.
