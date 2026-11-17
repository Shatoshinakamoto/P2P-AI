# Notes for 2026-11-17_062013Z_web_2901128

## 2026-11-17 06:20 UTC

npm audit --omit=dev (2026-11-17): next 16.3.0-16.4.4 has GHSA-mfr8-8qww-v76h (moderate, information disclosure with 'use cache' through unstable_cache). Pre-existing, not caused by this change; fix is a Next.js bump, left for a separate change.

## 2026-11-17 06:20 UTC

Checked after the build: .next/server/app contains favicon.ico, icon.png and apple-icon.png (with .body/.meta), so all three icons are emitted as static routes; favicon.ico is not printed in the route table by Next 16 but is built.
