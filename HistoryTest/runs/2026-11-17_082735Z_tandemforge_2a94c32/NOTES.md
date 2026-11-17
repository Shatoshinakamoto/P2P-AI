# Notes for 2026-11-17_082735Z_tandemforge_2a94c32

## 2026-11-17 08:28 UTC

Triage. Bandit: 19 Low/Medium hits, all in the e2e script (B603/B607/B404 argument-list subprocess calls with no shell, B105 on a token cap number and a False literal, B101 one assert, B108 the runner's --tmpfs /tmp mount, already triaged as a false positive in 2026-11-17_065831Z); none in the TandemForge modules. Semgrep: 1 finding, the gateway key passed in argv to the --client child (from C4c, CWE-214, loopback throw-away key). Fixed in P2P-AI d4755dc3 (the key goes through an owner-only file); checked again in the next scan run.
