#!/usr/bin/env bash
# G2 file history: gofmt, vet and every Go node test, chained so a failure fails the run.
set -euo pipefail
cd P2P-AI-Nodes/Go
test -z "$(gofmt -l internal/node/file_history.go internal/node/file_history_test.go internal/node/workspace_tool.go internal/node/workspace_sync.go internal/node/workspace_prune.go internal/node/node.go internal/node/workspace_sync_test.go internal/node/workspace_prune_test.go)"
go vet ./...
go test ./... -count=1 -v -run 'History|FileHistory' 2>&1 | grep -E '^(=== RUN|--- |ok|FAIL|PASS)'
go test ./... -count=1
