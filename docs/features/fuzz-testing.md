# Fuzz testing

## 1. Overview

Fuzz tests feed a parser input it was never written for, and check that it neither crashes nor breaks its own
promises. The repository has fuzz tests for two components so far:

| Component | Where | Details |
|---|---|---|
| C++ distributed runtime | `distributed-ai-model-network/runtime/fuzz/` | six libFuzzer-compatible targets (plans, frames, messages, GGUF, decompression, plan and trust files, command lines): [runtime fuzzing page](../../distributed-ai-model-network/docs/features/fuzzing.md), [command page](../commands/runtime-fuzz-targets.md) |
| Go gateway | `P2P-AI-Gateways/Go/internal/gateway/fuzz_inputs_test.go` | five native Go fuzz tests for the untrusted JSON inputs (this page) |

Not covered yet: the Python, TypeScript and Rust gateways, and the five node implementations. These are tracked in
[MASTER-TODO.md](../MASTER-TODO.md) section 2.

## 2. How it works (Go gateway)

The tests use Go's built-in fuzzing (`testing.F`, Go 1.18 and later).

- Every plain `go test` runs each fuzz test's seed corpus as an ordinary test. This includes the `-race` run in
  CI and in [manual-test-procedure.md](../manual-test-procedure.md).
- `go test -fuzz` mutates the seeds with coverage guidance. When an input fails, Go saves it under
  `testdata/fuzz/<FuzzName>/`, and from then on it runs as part of the seed corpus.

| Fuzz test | Input it stands for | Checked beyond "no panic" |
|---|---|---|
| `FuzzParseChatRequest` | a client's `/v1/chat/completions`, `/api/chat` or `/api/generate` body, after `readBody` | A refusal is a 400 `invalid_request` with a fixed printable message. An accepted request has a model name of 1 to 200 bytes, messages that pass `ValidateMessages` and tools that pass `ValidateTools`. Only allow-listed generation options pass, and an OpenAI `max_tokens` becomes a positive integer `num_predict`. Attachment ids are neither empty nor repeated. Everything can be serialized for the node. |
| `FuzzPlanRequest` | an admin's `POST /v1/admin/plans` body | Parse and sign errors are printable and never internal. A signed plan passes its own validation, verifies with the plan key, fits the 16 KiB Open-frame bound, and an independent reference decoder of `P2PGPU-PLAN-V1` reads it back to the same fields. That decoder is written from the format description and shares no code with the encoder. |
| `FuzzNodeAttachMessages` | any body a node posts to `hello`, `auth`, `capabilities`, `heartbeat`, `events` or `command_result` on the node port | No status outside 200, 400, 401, 403, 404, 409, 413, 429 and 503. A 500 means a handler panicked. Every answer is a JSON object. The attached test node's session still works after every input, so no input can end it or take it over. |
| `FuzzDecodeResult` | a node's `result_gzip_b64` and `result_sha256` | A result is never larger than 8 MiB, which covers gzip bombs. When the node sent a digest, an accepted result matches it. |
| `FuzzDecodeSharedNode` | a node record and model list read back from the shared Redis registry | An accepted record passes the SSRF endpoint check again, and has a matching id, at most 256 models of under 200 bytes each, and a finite, non-negative last-seen time. |

`FuzzNodeAttachMessages` drives the real node-port handler in-process with `httptest`. Its gateway has node
attachment on, and one node is attached with a genuine hello, auth and capabilities exchange. That node's key
comes from a public TEST-ONLY seed, so the saved corpus stays valid between runs. The per-IP rate limit and the
lockout are raised in that one test so that inputs reach the message handlers. The limits themselves are tested
in `node_attach_test.go`.

## 3. How it is secure

| Threat | Control the tests check | Reference |
|---|---|---|
| A crafted body crashes a handler | the node port must never answer 500; the parsers are called directly, so a panic fails the test | CWE-248, CWE-400 |
| Internal details or input echoed in errors | refusals must be fixed printable ASCII | CWE-209, CWE-117 |
| Client-controlled options reaching nodes | only allow-listed option keys pass | CWE-20 |
| A plan the C++ workers would decode differently | independent decode of every signed plan | CWE-347 |
| Session hijack or termination from the node port | the real session token keeps working after every input | CWE-287, CWE-384 |
| Gzip bombs in node results | 8 MiB cap on every accepted result | CWE-409 |
| Tampered results | digest enforced when present | CWE-345 |
| Redis widening what the API accepts (SSRF) | endpoint check re-run on every accepted record | CWE-918 |

Fuzzing every parser of untrusted input is dynamic analysis under NIST SSDF PW.8 and SP 800-53 SA-11(8), and
supports SI-10. These tests alone do not make the gateway compliant with any of those controls.

## 4. How to use it

Run the seed corpora with the normal tests:

```sh
cd P2P-AI-Gateways/Go
go test -race ./internal/gateway
```

Fuzz one test at a time. Go allows only one `-fuzz` pattern per run.

```sh
go test ./internal/gateway -run '^$' -fuzz '^FuzzNodeAttachMessages$' -fuzztime 60s
```

- When an input fails, `go test` prints the failure and the path of the saved input under
  `internal/gateway/testdata/fuzz/`. Fix the code, keep the file (it is now a regression test) and commit it.
- `-parallel N` sets the number of fuzzing workers (default `GOMAXPROCS`).
- `-fuzzminimizetime` limits how long Go spends shrinking a failing input.
- Full list of flags: <https://pkg.go.dev/cmd/go#hdr-Testing_flags>.

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Go toolchain | `go 1.26.0` (from `go.mod`) | `testing.F` fuzzing, `net/http/httptest`, `crypto/ed25519` | no new module. `govulncheck ./...` was not run here (needs the vulnerability database); run it before release |

No third-party test dependency.

## 6. Limitations and known risks

- Native Go fuzzing has no sanitizer. It finds panics, hangs and broken invariants, not data races; use
  `go test -race` for those.
- The tests check what the parsers promise today. They do not check that generation options are in range,
  because the gateway does not range-check them yet. A request can ask for any number of output tokens, and
  Ollama's `num_predict: -1` (no limit) passes through. The only bound today is the job timeout
  (`NODE_TIMEOUT_SEC`). The gateway-side bounds are being added in PR #45: `GATEWAY_MAX_OUTPUT_TOKENS`, with
  ranges for `num_ctx`, `temperature`, `top_p`, `top_k`, `seed` and `stop`. A node-side cap has been passed to the
  node-hardening work. The fuzz test will check the ranges once that PR is merged.
- `FuzzNodeAttachMessages` raises the pre-auth limits for its own gateway. It therefore does not test those
  limits under fuzzing.
- The Go fuzz tests run in CI only as seed corpora. Coverage-guided runs are manual (see
  [manual-test-procedure.md](../manual-test-procedure.md)).

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| `testing: will not fuzz, -fuzz matches more than one fuzz test` | Anchor the pattern: `-fuzz '^FuzzPlanRequest$'`. |
| `FuzzNodeAttachMessages` fails in setup with `hello = 429` | Something lowered the test's raised limits. Check `newFuzzAttach`. |
| A failure that does not reproduce | Run the saved input as part of the seeds: `go test ./internal/gateway -run '^FuzzName$/<file name>'`. |
| Disk fills during long runs | Go caches generated inputs under `$GOCACHE/fuzz`. Clear them with `go clean -fuzzcache`. |
