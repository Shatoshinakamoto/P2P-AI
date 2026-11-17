# Notes for 2026-11-17_084518Z_local-ci_c32d57f

## 2026-11-17 08:45 UTC

A first dry-run attempt on P2P-AI-IDE (about 08:42Z) was stopped by hand because npm ci hung: the scrubbed child environment dropped NODE_EXTRA_CA_CERTS, which the cloud proxy needs. pkill also ended the recorder, so that attempt left no run folder; it is recorded here instead. Fixed in this commit.
