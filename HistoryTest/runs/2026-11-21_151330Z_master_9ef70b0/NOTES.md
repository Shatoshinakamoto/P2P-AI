# Notes for 2026-11-21_151330Z_master_9ef70b0

## 2026-11-21 15:13 UTC

Correction to the counts (2026-11-21): the passed figure 1956 was an estimate. Counted tests in the logs: Python node 985 passed + 8 skipped, TypeScript node 324 passed + 4 skipped, Rust node integration 84, C++ node 165, ui-smoke 70, desktop app unit 19, desktop core 98, script tests 19 + 15 + 15 = 1794 passed, 12 skipped, 0 failed. The Go gateway and Go node suites report per package (every package ok, exit 0) and are not in that number. The run was on the uncommitted working tree on top of 9ef70b0; the commit that follows holds exactly that tree.
