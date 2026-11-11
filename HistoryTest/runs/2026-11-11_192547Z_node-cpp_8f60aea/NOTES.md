# Notes for 2026-11-11_192547Z_node-cpp_8f60aea

## 2026-11-11 19:26 UTC

Counts from logs/output.log: 77 pass, 0 fail (includes discovery_hysteresis with the reputation cases and discovery_auto_picks_fastest_open). Binary built from commit 8f60aea in a scratch build dir with -Werror; no warnings.

## 2026-11-11 19:26 UTC

Correction to the note above: the C++ CMakeLists does not set -Werror, so 'built with -Werror' is wrong. The build printed no compiler warnings with the project's own flags.
