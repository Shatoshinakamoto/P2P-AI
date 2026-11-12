# Notes for 2026-11-12_022245Z_gateway_ddf22cc

## 2026-11-12 02:24 UTC

7 of 7 faults caught. An earlier pass of the same script on commit e6d1868 (not recorded as its own run; its output was read in the session) caught 6 of 7: 'default off' was missed because every mission's project has stored flags, so the no-flags default was untested. Commit ddf22cc added a direct check of the helper; this run is after that fix.
