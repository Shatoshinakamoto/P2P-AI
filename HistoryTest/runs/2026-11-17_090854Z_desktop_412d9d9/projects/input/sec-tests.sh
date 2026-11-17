#!/usr/bin/env bash
# Security page change: every desktop check, chained so any failure fails the run.
set -euo pipefail
cd P2P-AI-Desktop/core
cargo fmt --check
cargo clippy --all-targets -- -D warnings
cargo test 2>&1 | grep -E "^test result|running|FAILED|panicked" || true
cargo test --quiet
cd ../app/src-tauri
cargo fmt --check
cargo clippy --all-targets -- -D warnings
cargo test --quiet
cd ..
npx tsc --noEmit -p .
npm test
npx vite build
npm run ui-smoke
