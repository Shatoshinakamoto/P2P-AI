# Notes for 2026-11-21_181550Z_docker-p2p_ecf8cbd

## 2026-11-21 18:31 UTC

Cause: the browser stage ran after the web smoke, which revokes the web's temporary gateway key at its end, so the web listed no models. Fixed in feadb7c (stages moved before the web smoke). All other stages passed.
