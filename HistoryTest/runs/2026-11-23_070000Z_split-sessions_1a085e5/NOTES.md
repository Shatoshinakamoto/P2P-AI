# Notes for 2026-11-23_070000Z_split-sessions_1a085e5

## 2026-11-23 07:12 UTC

Reported record: raw logs stayed on the PC (logs folder, s6-* files and folders) and were not copied. Counts: test_mtls 321 + ctest 16 + Go 22 + e2e 11 + 11 = 381 passed; 1 failed (ctest); 2 skipped (Go). test_mtls counts 321 on Windows vs 326 on Linux with no failures (platform-specific cases).
