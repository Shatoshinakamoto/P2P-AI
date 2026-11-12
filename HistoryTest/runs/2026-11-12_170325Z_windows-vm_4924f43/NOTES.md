# Notes for 2026-11-12_170325Z_windows-vm_4924f43

## 2026-11-12 17:03 UTC

Real fault in the commit under test, caught by this run: the new clean environment read $USER_PORTS directly, and with set -u an unset USER_PORTS (the test cases do not set it; compose sets it to an empty string) stopped the wrapper with exit 1 before any mode rule. 11 cases failed for that one reason. Fixed with ${USER_PORTS:-}; re-run follows on the fixed commit.
