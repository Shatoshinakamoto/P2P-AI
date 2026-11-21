# Notes for 2026-11-21_205927Z_tandemforge-static_0a89a60

## 2026-11-21 21:04 UTC

Failed only because this run's eslint call added --max-warnings 0 on all of pages/Settings.tsx, which has 2 older react-hooks/exhaustive-deps warnings (lines 63 and 78, from commit 5c9b0f5, not touched by I7). ruff, ruff format passed; tsc, i18n and npm audit did not run after eslint stopped. Re-run with the new files at --max-warnings 0 and the repository's own npm run lint: see the next tandemforge-static run.
