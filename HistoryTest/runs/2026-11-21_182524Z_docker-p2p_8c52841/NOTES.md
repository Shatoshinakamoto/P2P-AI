# Notes for 2026-11-21_182524Z_docker-p2p_8c52841

## 2026-11-21 18:31 UTC

Chat and the origin check passed. The fetch-based probe's control (the web origin) failed: Chromium refuses a page's fetch to another local address, so the probe could not tell no-route from blocked. Fixed in d372a09 (navigation probes); the next run passed.
