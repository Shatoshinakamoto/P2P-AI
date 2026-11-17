# Notes for 2026-11-17_024149Z_volunteer_a9dd70e

## 2026-11-17 02:42 UTC

check-dockerfile-pins exits 1 for 9 violations that were there before this change (inputs kept in older HistoryTest runs and deploy/Dockerfile.netem). The new Dockerfile.sandbox.dev-all-debian12 passes, and every one of its SHA-256 pins matches its five source Dockerfiles (checked with comm).
