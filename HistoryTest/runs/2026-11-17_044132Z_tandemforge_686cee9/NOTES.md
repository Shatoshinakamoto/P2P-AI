# Notes for 2026-11-17_044132Z_tandemforge_686cee9

## 2026-11-17 04:43 UTC

17 of 17 checks passed (logs/output.log). A first unrecorded try had the digest-mismatch check wrong in the test itself: it changed a file the copy already held, which the node correctly reused from the local copy instead of downloading; the script now adds a new file whose gateway bytes do not match. The recorded run uses the fixed script (artifacts/).
