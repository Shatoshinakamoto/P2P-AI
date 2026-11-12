# Notes for 2026-11-12_125618Z_desktop-commander_ef683f8

## 2026-11-12 12:56 UTC

Analysis (2026-11-12): verdict pass means the scan ran to the end, not that the package is clean. Findings: Desktop Commander 0.3.1 (MIT, published 2026-10-22; 0.3.2 of 2026-11-10 is under two weeks old) resolves to 650 npm packages, 3 with install scripts (desktop-commander, puppeteer, fsevents). npm audit: 2 high (zod memory exhaustion on oversized collections; desktop-commander itself through exceljs, glob and zod) and 4 moderate (exceljs via uuid, glob AbortSignal traversal, minimatch globparts DoS, uuid buffer bounds). Advisory ids are in results/dca_out/npm_audit.json. Decision: not bundled in this slice; the desktop-commander bundle gives the same tools from our own sandbox code. An opt-in upstream image would need overrides that clear these advisories, --ignore-scripts and a lockfile with integrity hashes. Four maintainer emails in the lockfile were redacted by the recorder.
