# Notes for 2026-11-17_060858Z_tandemforge_8415fcf

## 2026-11-17 06:11 UTC

Analysis: 3 failures in tests/test_p2pai_provider.py (886 passed, 6 skipped). The phase 1 provider tests run with an in-memory database and no connections folder, so the new usage counters had nowhere to be saved and every env gateway call was refused. Fixed in TandemForge a8ff0d3 (counters stay in memory when nothing is stored on disk); see the next tandemforge suite run at a8ff0d3.
