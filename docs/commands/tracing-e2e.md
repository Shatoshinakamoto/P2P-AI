# `scripts/tracing_e2e.py` -- request tracing against a real Jaeger

**Purpose:** checks the Go gateway's opt-in tracing ([features/request-tracing.md](../features/request-tracing.md)) end to end: a real Jaeger accepts the gateway's OTLP/HTTP JSON, chat requests show the expected span tree, and no prompt, answer or secret reaches the backend.

**Synopsis:** `python3 scripts/tracing_e2e.py`

**Privileges:** a normal user who can run Docker. No root; nothing is published beyond 127.0.0.1.

**Options:** none.

**What it does:**
1. Starts `jaegertracing/jaeger:2.23.0@sha256:3823829974ccfc2485d2e48b165579091f32295022ae80ca49704e2f4834116e` with `--cap-drop ALL`, `--security-opt no-new-privileges:true`, `--read-only`, a noexec `/tmp` tmpfs, `--memory 512m`, `--pids-limit 256`, and its OTLP (4318) and query (16686) ports on random 127.0.0.1 ports.
2. Builds the Go gateway (`go build ./cmd/gateway`) into a temporary folder and starts `deploy/mock_ollama.py` on 127.0.0.1 as the gateway's local Ollama.
3. Starts the gateway with random per-run secrets, `GATEWAY_TRACING=otlp` and the Jaeger endpoint; sends a non-streamed and a streamed `/api/chat` with a marker prompt, and a `/v1/status` with a wrong key.
   Jaeger starts with the volunteer overlay's own configuration (`deploy/volunteer/tracing/jaeger.yaml`, read-only) and `TRACES_MAX_TRACES=100`. Two checks (since 2026-11-23): only `0.0.0.0:4318`, `0.0.0.0:16686` and `127.0.0.1:16685` listen in the container (`netstat -lnt`), and a search deeper than 100 traces is refused with Jaeger's "max traces" error, which shows the bound applies.
4. Reads the spans back through Jaeger's API v3 (`/api/v3/traces`) and checks: two inference traces; one `node.attempt` child per request naming `local-ollama` over `http`; status 200 and the model on the request span; the refused request traced with `p2p.error_code=unauthenticated`; no prompt, answer, admin key, enrollment token or signing key in any span; `trace_id` in the access log; no export errors.
5. Removes the container and stops the processes, also on failure.

Docker flags used (full list: https://docs.docker.com/reference/cli/docker/container/run/): `-d`, `--rm`, `--name`, `--cap-drop ALL`, `--security-opt no-new-privileges:true`, `--read-only`, `--tmpfs`, `--memory`, `--pids-limit`, `-p 127.0.0.1:<port>:<port>`. None is dangerous; the script never uses `--privileged` or host networking.

**Environment:** reads `PATH` (to find `go` and `docker`); passes the gateway only the variables it needs.

**Exit codes:** `0` all checks passed, `1` a check failed, `2` setup error (Docker, build, a process that did not start).

**Output:** one `PASS`/`FAIL` line per check, then `N passed, M failed`.

**Examples:**
```bash
python3 scripts/tracing_e2e.py                                   # basic
python3 scripts/history_test.py run --area tracing --kind e2e \
  --title "Tracing against Jaeger" --what "..." --how "..." --by "<thread>" -- python3 scripts/tracing_e2e.py   # recorded
```
