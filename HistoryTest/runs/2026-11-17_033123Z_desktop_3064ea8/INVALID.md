# This run is marked INVALID: 2026-11-17_033123Z_desktop_3064ea8

## 2026-11-17 03:31 UTC

Reason: cargo fmt --check failed (control.rs test and pull_live.rs not formatted), so the && chain skipped clippy and the core tests; the recorder saw exit 0 from the last command and the verdict pass was given before reading the log. The app part (16 unit, 38 smoke) did run. Superseded by the next desktop run.

The files of the run are kept as they were recorded.
