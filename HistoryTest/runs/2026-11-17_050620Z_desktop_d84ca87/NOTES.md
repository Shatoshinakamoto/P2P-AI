# Notes for 2026-11-17_050620Z_desktop_d84ca87

## 2026-11-17 05:08 UTC

The exit code 1 is from the Python step only: this container has no pytest installed, so the Python node tests did not run (not a test failure). Desktop core tests and the Go build and vet passed. PR #512 changes no Python node file; main's Python changes carry their own runs (#531, #532). Superseded by 2026-11-17_050641Z_desktop_d84ca87.
