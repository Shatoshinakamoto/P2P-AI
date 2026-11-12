# Test Results -- v0.1.0
- Go tests (scheduler: 6, worker policy: 14 cases): **WRITTEN, NOT EXECUTED** (no Go toolchain in sandbox).
- control.proto: **NOT COMPILED** (no protoc). Reviewed by hand only.
- Required before relying on any of it: `gofmt -l . && go vet ./... && go test ./...` in gateway/ and worker/; `buf lint` on protocol/.

## Web platform (2026-10-30)
- tsc, eslint, next build: pass; vitest 11/11; Playwright 13/13 (chromium); npm audit --omit=dev: 1 high (zod 3, accepted).
