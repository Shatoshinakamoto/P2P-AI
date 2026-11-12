# Notes for 2026-11-12_183129Z_redis-modes_0b79c4e

## 2026-11-12 18:31 UTC

NEGATIVE CONTROL (expected exit 1): clusterPrefix temporarily changed to drop the {prefix} hash tag; cluster mode then fails with CROSSSLOT in 8 of 9 tests. The change was reverted before commit. Proves the hash tag is what keeps the scripts legal on Redis Cluster.
