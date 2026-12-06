# Notes for 2026-12-05_201848Z_licence_2c6ec26

## 2026-12-05 20:22 UTC

Result: internal/licence ok; internal/gateway 1 failure: TestConfigSchemaMatchesConfig (the new GATEWAY_LICENCE_POOLS setting was missing from the admin config schema). Fixed in the next commit by adding LICENCE_POOLS to configSchema; the full re-run is the next licence run.
