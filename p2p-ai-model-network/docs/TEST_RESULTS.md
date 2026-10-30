# Test Results -- v0.1.0
- Go tests (scheduler: 6, worker policy: 14 cases): **WRITTEN, NOT EXECUTED** (no Go toolchain in sandbox).
- control.proto: **NOT COMPILED** (no protoc). Reviewed by hand only.
- Required before relying on any of it: `gofmt -l . && go vet ./... && go test ./...` in gateway/ and worker/; `buf lint` on protocol/.
