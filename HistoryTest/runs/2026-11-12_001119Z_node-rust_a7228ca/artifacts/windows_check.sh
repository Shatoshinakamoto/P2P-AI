#!/usr/bin/env bash
# Type-checks and lints the Rust node, with its tests, for x86_64-pc-windows-gnu from Linux.
# ring's build script only compiles and links its C part; `cargo check` links nothing, so the script is
# replaced by an empty override (no C cross compiler is installed). Nothing is run on Windows.
set -euo pipefail
cd "$1"
cfg='target.x86_64-pc-windows-gnu.ring_core_0_17_14_.rustc-link-lib=[]'
export CARGO_TARGET_DIR="$2"
cargo check --locked --target x86_64-pc-windows-gnu --all-targets --config "$cfg"
cargo clippy --locked --target x86_64-pc-windows-gnu --all-targets --config "$cfg" 2>&1 | grep -E "^(warning|error)" | sort | uniq -c
