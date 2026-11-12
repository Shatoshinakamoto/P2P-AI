# Notes for 2026-11-12_001119Z_node-rust_a7228ca

## 2026-11-12 00:11 UTC

The clippy lines are counted without their file locations. A full clippy run for the same target just before this run (same commit, not archived) placed all five: src/pull_quota.rs lines 47 and 124 (neg_cmp_op_on_partial_ord), tests/discovery.rs lines 230 and 359 (useless_vec), tests/integration.rs line 1429 (type_complexity). All five predate this change and appear on Linux too; none is in the new self-training files.
