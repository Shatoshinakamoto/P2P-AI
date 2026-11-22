# Notes for 2026-11-22_003805Z_tandemforge-static_100a645

## 2026-11-22 00:38 UTC

ruff check passed. ruff format --check failed only on scripts/bench.py, which this change does not touch: ruff 0.17.5 (the newest, installed fresh) formats it differently from the version the PC CI uses, where it passes. The two changed files are formatted.

## 2026-11-22 00:38 UTC

Correction to the note above: that bench.py passes formatting on the PC CI is not checked here; it is unchanged on main since before this fix.
