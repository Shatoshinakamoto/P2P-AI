# Notes for 2026-12-07_094654Z_volunteer_4c4af4f

## 2026-12-07 09:47 UTC

Failed on the options checker only: setup.sh had the root-keys regex inline instead of as root_keys_re (and docs/run-without-the-app.md was stale). Fixed in later commits; re-run 2026-12-07_094735Z_volunteer_1ea7925 passes.
