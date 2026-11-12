# Nodes: shutdown, cancellation, retry and reconnect (NODE-SPEC 11)

## 1. Overview

The five nodes (Python, TypeScript, Go, Rust, C++) used to handle the end of their life in five different ways:

- On SIGINT or SIGTERM, some exited at once and left their running jobs open on the gateway. The gateway only noticed
  when the node's heartbeat timed out, so users waited for a job that could no longer finish.
- A `completed` event or a command result lost to a short gateway outage was never sent again. The job stayed open on
  the gateway until its timeout.
- After a gateway restart, every node reconnected after exactly 1, 2, 4, ... seconds. Many nodes hit the gateway at
  the same moment.
- Cancellation was checked only between chunks in some nodes. A cancelled job could still call Ollama.

NODE-SPEC section 11 now describes one lifecycle, and every node implements it the same way:

| Rule | What the node does |
|---|---|
| Reconnect | After a failed cycle it waits `b × (0.5 + r ÷ 2)`, where `r` is in [0, 1). `b` starts at 1 s, doubles up to 60 s, and goes back to 1 s after a cycle that works. |
| Retry | A terminal job event (`completed`, `error`) or a command result is sent at most 3 times, 0.5 s and then 1 s apart. It is sent again only after a network error, 429 or 5xx, and never once shutdown has begun. The Go node also sends other job events again after a 429 (same attempts and delays; since 2026-11-12). |
| Cancellation | `cancel_job` is checked before the Ollama call and after every streamed chunk. The job ends with `error{cancelled, "job cancelled"}`. |
| Shutdown | No more heartbeats, the status server closes, and new jobs are refused with `unavailable`. Running jobs end with `error{unavailable, "node shutting down"}`. The node waits at most 5 s, then exits with code 0. |

| Language | Rules module | Shutdown and drain | Signals |
|---|---|---|---|
| Python | `p2pnode/lifecycle.py` | `Executor.shutdown`, `wait_idle`; `Node.shutdown`, `_drain`, `drained` | `p2pnode/__main__.py`: SIGINT, SIGTERM, SIGBREAK (Windows) |
| TypeScript | `src/lifecycle.ts` | `Executor.shutdown`, `waitIdle`; `Node.shutdown`, `drain`, `drained` | `src/cli.ts`: SIGINT, SIGTERM; on Windows also SIGBREAK and SIGHUP (console closed) |
| Go | `internal/node/lifecycle.go` | `Executor.Shutdown`, `WaitIdle`; `Node.Shutdown`, `drain`, `Drained` | `cmd/p2pnode/main.go`: `os.Interrupt`, SIGTERM (Go maps Ctrl+C, Ctrl+Break, console close, logoff and system shutdown onto these on Windows) |
| Rust | `src/lifecycle.rs` | `Executor::shutdown`, `wait_idle`; `Node::shutdown`, `drain`, `drained` | `lifecycle::install_signal_handlers`: SIGINT, SIGTERM; `SetConsoleCtrlHandler` for Ctrl+C and Ctrl+Break on Windows |
| C++ | `src/lifecycle.cpp` | `Executor::shutdown`, `wait_idle`; `Node::stop`, `drain`, `drained` | `src/main.cpp`: SIGINT, SIGTERM, SIGBREAK (Windows) |

The numbers are shared test vectors in `spec/vectors.json` under the key `backoff`: 9 delay cases, 5 doubling cases,
16 retry status cases, plus the attempt count, the retry delays and the grace period. Every language's unit tests read
them.

## 2. How it works

```mermaid
sequenceDiagram
  participant OS
  participant Node as node run loop
  participant Exec as executor
  participant Job as job thread
  participant GW as gateway
  OS->>Node: SIGINT / SIGTERM (handler only sets a flag)
  Node-->>Node: loop ends, no more heartbeats
  Node->>Node: close status server
  Node->>Exec: shutdown(): refuse new jobs, mark every job "unavailable"
  Job->>Exec: next chunk: stop code set?
  Job->>GW: error{unavailable, "node shutting down"} (sent once, no retry)
  Node->>Exec: wait_idle(5 s)
  alt every job ended
    Node-->>OS: exit 0, threads joined
  else a job is stuck before its first chunk
    Node-->>OS: exit 0 at once (stuck thread not joined)
  end
```

1. **Signal.** The handler only sets an atomic flag or an event. The run loop reads the flag between heartbeats and
   during its sleep. It checks every 50 ms or less, so shutdown starts within that time.
2. **Step 1: stop taking work.** The loop sends no more heartbeats, so no new command arrives. The loopback status
   server closes. A `run_inference` still being handled from the last heartbeat is refused with `unavailable`, both as
   the command result and as the job's `error` event.
3. **Step 2: stop the jobs.** `Executor.shutdown()` refuses every new `admit` and marks each running job with the stop
   code `unavailable`. A job checks its stop code before it calls Ollama and after every chunk. When it sees the code,
   it closes the Ollama stream and sends `error{unavailable, "node shutting down"}`. `cancel_job` uses the same path
   with the code `cancelled`.
4. **Step 3: wait, but not forever.** The node waits at most `SHUTDOWN_GRACE_S` (5 s) for the executor to become idle.
   The Rust and C++ nodes also wait for a background `auto_load`. A job blocked before Ollama's first chunk can't see
   its stop code. After the grace period the node gives up on it: `drained` is false, and the CLI exits without joining
   the thread:
   - Python calls `os._exit`.
   - Rust calls `process::exit`.
   - C++ calls `std::_Exit`, after flushing its output.
   - Go and TypeScript exit the process anyway.
   The stuck job's connection to Ollama closes with the process.
5. **Retries.** `send_with_retry(send, stopping)` makes the first attempt always. It makes a further attempt only while
   `attempt < 3`, the failure is retryable (`retryable(status)`: 0, 429 or 500-599) and `stopping()` is false. It
   checks `stopping()` again after each wait. A failure that is not an HTTP error counts as status 0. `post_event` uses
   it only for terminal events, because progress events must stay in order. The command-result call always uses it.
6. **Reconnect.** A failed cycle sleeps `jittered(b)` and then sets `b = next_backoff(b)`. The sleep ends early on
   shutdown. A 401 on an authenticated call clears the session, so the next cycle registers again.

7. **Model commands (Go, Python and TypeScript nodes).** `load_model` and `unload_model` run on one background model worker,
   in the order received, so a pull that downloads for minutes no longer stops the heartbeats (NODE-SPEC 3.2, "Model
   commands"). At most 8 wait behind the running one; one more is refused with `resource_exhausted` /
   `model queue full`. At shutdown no queued command starts, a running pull stops at its next progress line, both
   answer `unavailable` / `shutting down`, and the node waits for the worker for the same `SHUTDOWN_GRACE_S`.
   Enforcing `max_loaded_models` on the loop skips a round while a model command holds the model lock.

Loaded models stay loaded in Ollama, and the next start reconciles them. `--once` is unchanged: one cycle, wait for the
jobs it started, then exit 0 or 1.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A failing or hostile gateway makes the node retry forever or spin | At most 3 attempts with fixed 0.5 s and 1 s waits; the reconnect backoff is capped at 60 s | CWE-400, CWE-835; NIST SP 800-53 SC-5 |
| Many nodes reconnect at once after a gateway restart (thundering herd) | Equal jitter: each node waits between half and all of its backoff | SC-5 |
| The node repeats a request the gateway refused | Only network errors, 429 and 5xx are retried; 401, 403, 404 and every other 4xx are final (fail closed) | OWASP ASVS V7.4; fail closed |
| A stuck backend keeps a stopping node alive | The grace period is fixed at 5 s; stuck job threads are abandoned, not joined | CWE-400, CWE-404; SC-24 (fail in a known state) |
| Jobs end without a terminal state, and users wait for the job timeout | Every admitted job ends with `unavailable` or `cancelled`; terminal events are retried | SC-24; availability |
| Work starts on a node that is shutting down | `admit` refuses with `unavailable` once shutdown began, and so does the command handler | deny by default |
| A signal handler corrupts state | Handlers only store to an atomic flag or set an event, which is async-signal-safe | CWE-479, CWE-364 |
| A long model download stops the heartbeats, so the node leaves routing (Go, Python and TypeScript nodes) | Model commands run on a background worker with a queue of 8; the loop never waits for it | CWE-400, CWE-770; SC-5 |
| Error text leaks internals | Fixed messages only: `job cancelled`, `node shutting down` | ASVS V7.4 |
| The jitter generator is mistaken for a secret source | It uses the ordinary random generator on purpose and is marked so (`nosec B311`, `#nosec G404`, comments in Rust and C++). Keys and nonces still come from each language's CSPRNG. | CWE-338 (not applicable: not a secret) |

These are engineering controls. They don't by themselves make the project compliant with any standard; that needs a
formal assessment.

## 4. How to use it

Nothing needs to be set up. Stop a node the normal way and it shuts down gracefully:

```bash
# Foreground: press Ctrl+C. A service or container manager sends SIGTERM:
kill -TERM "$(pgrep -f p2pnode)"
docker stop p2p-node            # Docker sends SIGTERM and waits 10 s before SIGKILL (more than the 5 s grace)
systemctl stop p2p-node         # systemd sends SIGTERM (default TimeoutStopSec=90s)
```

On Windows, press Ctrl+C or Ctrl+Break in the node's console. A service wrapper should send Ctrl+Break to the
process group, or give the process at least 6 s before it kills it.

The node logs `stopped` on stderr. If a job was stuck inside Ollama, it logs
`shutdown: N job(s) still waiting for Ollama, abandoning them` first. The Rust and C++ nodes say
`N job(s) or an auto-load still waiting for Ollama`.

The grace period, the retry count and the delays are fixed constants, not config keys. That keeps the five nodes
identical and stops a config file from turning them into an unbounded wait.

## 5. Dependencies

None added or changed. Each node uses only its standard library:

- Python: `random`, `signal`, `threading`.
- TypeScript: `Math.random`, `process.on`.
- Go: `math/rand/v2`, `os/signal`.
- Rust: `rand`, which was already a dependency. The signal hook calls the C library's `signal()` on Unix and
  `SetConsoleCtrlHandler` from `kernel32` on Windows directly, so no new crate is needed.
- C++: `<random>`, `<csignal>`, `std::_Exit`.

## 6. Limitations and known risks

- **Node Manager stop.** The Node Manager (`p2pmanager`) asks the node to shut down and kills it only if it is still
  running after 10 s. On Linux and macOS it sends SIGTERM. On Windows (since PR #65) it starts the node in its own
  process group and sends `CTRL_BREAK_EVENT`; the windowed manager briefly attaches to the node's hidden console to do
  so. If that cannot be delivered it stops the node hard (`TerminateProcess`), and the node's jobs then end on the
  gateway only at the heartbeat timeout; the manager logs "graceful stop not possible" when that happens. The
  uninstaller always stops the node hard. See [node-manager.md](node-manager.md).
- **Closing the console window.** In Python, Rust and C++, closing the console window, logging off or shutting Windows
  down is not handled. Windows ends the process after a few seconds without the graceful steps. Go and TypeScript do
  handle closing the console.
- **A retried event can arrive twice** when only the gateway's answer was lost. The gateway ignores events for a job
  that has already ended, so a duplicate `completed` has no effect.
- **Progress events are not retried** after a network error or a 5xx (the Go node retries them after a 429, when the
  gateway asked for a slower pace). A `token` event lost to an outage is gone. The final `completed` event carries
  `result_sha256` of the whole output (and the compressed output itself when it is large enough), and the Go node also
  sends `token_events`; since 2026-11-12 the gateway checks both, so a gap fails the job instead of cutting the answer.
- **Abandoned jobs.** A job stuck before Ollama's first chunk gets no `unavailable` event. The gateway sees the node
  stop heartbeating and fails the job over after its heartbeat timeout.
- **Model commands still block the loop in two nodes.** The Rust and C++ nodes still run `load_model`
  and `unload_model` inside the heartbeat loop, so a long pull takes them out of routing until it ends. A model load
  that Ollama itself is slow to finish (not a pull) can outlast the 5 s grace at shutdown; the node then exits and the
  gateway sees the load fail at its own timeout.
- **Retry delays block the sending thread.** A command result's retry delays the next command in the same heartbeat
  by at most 1.5 s. This is bounded, and the delays are skipped once shutdown begins.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `shutdown: N job(s) still waiting for Ollama, abandoning them` | Ollama didn't send the first chunk within 5 s (a model loading from disk, or a hung backend) | Nothing is needed; the gateway fails the job over. Check `ollama ps` and the Ollama log if it happens often |
| The gateway shows jobs open for a minute after a node stopped on Windows | The node was stopped hard: by the uninstaller, by Task Manager, or by the Node Manager after "graceful stop not possible" in its node log | Stop the node from the dashboard or tray, or with Ctrl+C or Ctrl+Break in its console |
| The gateway log shows the same `completed` event twice | The first attempt reached the gateway but its answer was lost, so the node sent it again | Expected; the duplicate is ignored |
| Nodes reconnect at different times after a gateway restart | Jitter: each node waits between half and all of its backoff | Expected |
| A node waits up to a minute before reconnecting | The backoff doubled to its 60 s cap during a long outage | Expected; it goes back to 1 s after the first cycle that works. Restart the node to reconnect at once |
| `docker stop` takes 5 s | A job was stuck inside Ollama, so the node waited for the full grace period | Expected; the node exits after 5 s, before Docker's 10 s kill |
