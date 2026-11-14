# Notes for 2026-11-14_124507Z_desktop-commander-deps_a708aea

## 2026-11-14 12:45 UTC

Fail is the audit's own exit code: npm audit exits 1 while the zod high advisory (GHSA-mrhx-c7xc-m3w5) is in the tree, and set -e then stopped the script before its other sections. The zod finding is the accepted risk in docs/SECURITY-LOG.md (2026-11-14). The next run records the audit result without stopping.
