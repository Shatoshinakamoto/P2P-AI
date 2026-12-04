# Notes for 2026-11-21_155126Z_master-compose_cdd7b5c

## 2026-11-21 15:53 UTC

Counts: registry tests 20; container hardening 3 (hub, registry, stuns: non-root, read-only root, cap_drop ALL, no-new-privileges, loopback-only ports); internet configuration publishes only stuns 3478/udp: 1; local run against the containers 17 passed; native local run 18 passed = 59 passed, 0 failed. Code under test: the uncommitted working tree on top of cdd7b5c (the next commit holds it). Not tested here: the tunnel and quick-tunnel profiles (rendered by compose config only; trycloudflare.com is blocked from this network). Before this run, one unarchived try of the Compose mode passed 17/17 on a stack that had been started earlier.
