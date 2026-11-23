#!/bin/sh
# TEST HARNESS ONLY. Usage (from the repository root): run.sh <folder holding the two zz_*_test.go files>
# 1. the gateway module writes the steps it builds for every format_check checker and rerun_failures checker;
# 2. the node module's real runner code checks and runs exactly those steps on a small broken project.
# The two harness files are copied into the modules for the run and removed again, whatever the outcome.
set -u
X="$1"
ROOT="$PWD"
STEPS="$(mktemp)"
trap 'rm -f "$ROOT/P2P-AI-Gateways/Go/internal/gateway/zz_export_steps_test.go" "$ROOT/P2P-AI-Nodes/Go/internal/sandbox/zz_run_steps_test.go" "$STEPS"' EXIT
cp "$X/zz_export_steps_test.go" "$ROOT/P2P-AI-Gateways/Go/internal/gateway/" || exit 2
cp "$X/zz_run_steps_test.go" "$ROOT/P2P-AI-Nodes/Go/internal/sandbox/" || exit 2
(cd "$ROOT/P2P-AI-Gateways/Go" && FMT_STEPS_OUT="$STEPS" go test ./internal/gateway -run 'TestZZExportFormatAndRerunSteps' -count=1 -v 2>&1 | grep -v '^=== ') || exit 1
(cd "$ROOT/P2P-AI-Nodes/Go" && FMT_STEPS_IN="$STEPS" go test ./internal/sandbox -run 'TestZZFormatAndRerunStepsInTheRealRunner' -count=1 -v 2>&1 | grep -v '^=== ')
