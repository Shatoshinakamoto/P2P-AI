# scripts/selftrain_e2e.py

Native end-to-end check of idle evaluation jobs
([../features/network-self-training.md](../features/network-self-training.md) sections 2.3a to 2.3e, ADR-023 slices
S2c and S2b). It builds the Go gateway and, by default, the Go node from the checkout (`--node python`, `--node typescript`,
`--node rust` or `--node cpp` runs that node instead), starts them with the test-only mock Ollama as plain processes on loopback, and checks the whole path: the node opts in and reports idle, the gateway sends one signed
`eval_job`, the node runs eight generations, the gateway grades them and stores one score row, and the admin pause
switch works. Added 2026-11-11; `--node` added the same day. Needs Python 3.9+ (standard library only) and the Go
toolchain; `--node python` also needs the Python node's one dependency, `cryptography`
(`P2P-AI-Nodes/Python/requirements.txt`), in the interpreter that runs the script; `--node typescript` (added
2026-11-11) needs Node.js 20 or newer and `npm ci` run once in `P2P-AI-Nodes/TypeScript`; `--node rust` (added 2026-11-11)
needs the Rust toolchain (`cargo`); `--node cpp` (added 2026-11-12) needs CMake 3.16+ and a C++17 compiler, or an
already built node binary given with `--cpp-bin`. The script itself downloads nothing; `cargo build --locked` fetches
the locked crates once if they are not cached yet, as `go build` does with modules, and the C++ build fetches the
node's four pinned dependencies, each checked against its SHA-256 pin in `P2P-AI-Nodes/CPP/CMakeLists.txt`. No root,
no Docker.

```
python3 scripts/selftrain_e2e.py [--node go|python|typescript|rust|cpp] [--cpp-bin FILE] [--timeout S] [--idle-after S] [--keep]
                            [--ollama-url http://127.0.0.1:PORT --model NAME]
                            [--expect-blocked battery_unknown|user_input]
                            [--expect-idle-lost window|user_input [--hang S]]
```

| Flag | Default | Allowed | What it does | Security |
|---|---|---|---|---|
| `--node` | `go` | `go`, `python`, `typescript`, `rust`, `cpp` | Which node implementation runs against the Go gateway. `go` builds `P2P-AI-Nodes/Go`; `python` runs `python -m p2pnode` from `P2P-AI-Nodes/Python` with the interpreter that runs the script, with the GPU probe off (`P2P_NODE_GPU_PROBE=0`); `typescript` compiles `P2P-AI-Nodes/TypeScript` into the work folder with the compiler that `npm ci` installed (`node_modules/typescript/bin/tsc`, never `npx`, so nothing is fetched and the checkout stays clean) and runs it with `node`, GPU probe off; `rust` builds `P2P-AI-Nodes/Rust` with `cargo build --locked --bin p2pnode` (the exact `Cargo.lock` versions) into the node's own git-ignored `target/` folder, copies the binary into the work folder and runs it, GPU probe off; `cpp` configures `P2P-AI-Nodes/CPP` with CMake in the work folder (`-DCMAKE_BUILD_TYPE=Release`, the checkout stays clean), builds the `p2pnode` target, copies the binary and runs it, GPU probe off. | none: the same checks, the same loopback-only set-up |
| `--cpp-bin` | none | a file | With `--node cpp` only: run this already built `p2pnode` binary (copied into the work folder) instead of building one. For machines that build the C++ dependencies offline (see `P2P-AI-Nodes/CPP/README.md`). Any other use exits 2. | The script runs the file you name: give it a binary you built from this checkout, never one from elsewhere. |
| `--timeout` | 180 | 30-900 | Seconds to wait for the first score after the node started. | none |
| `--idle-after` | 60 | 60-600 | The node's `self_training.idle_after_s`: how long it must be quiet before it reports idle. 60 is the lowest value a node accepts. | none |
| `--ollama-url` | none (the mock) | `http://<loopback>:<port>`: host `127.0.0.1`, `localhost` or `::1`, explicit port, no path, user, query or fragment | Real-model mode (added 2026-11-14): use an Ollama that already runs on this machine instead of the mock. Needs `--model`. Anything outside the allowed form exits 2. | The allow-list keeps the eval prompts and the model commands on this machine (CWE-918). The node is given `allowed_models: [NAME]` and `auto_load: false`. |
| `--model` | none | an Ollama model name (`^[A-Za-z0-9][A-Za-z0-9._/-]{0,95}(:[A-Za-z0-9._-]{1,64})?$`), already installed | Real-model mode: the model the node measures. The script never pulls: a model that is not in `/api/tags` exits 2. It also exits 2 when the Ollama has **another** model loaded, so the run never measures, pins or unloads a model you are using. When the model is not loaded yet, the script loads it (keep alive 900 s) and unloads it at the end, because the node's eval calls set `keep_alive: -1`. When it was already loaded, it stays loaded. Any score from 0 to 8 passes, and the generation count check is reported as SKIP. | Loading a model takes memory and, on a CPU, minutes; use a small model such as `qwen2.5:3b`. While the run lasts, do not load two more models in the same Ollama: the node's cap of 2 loaded models would unload the largest. |
| `--expect-blocked` | none | `battery_unknown`, `user_input` | Blocked mode (added 2026-11-14): the named idle rule keeps its node default (`never_on_battery: true` or `require_no_user_input: true`) and the check becomes "the node never turns idle and nothing is sent": after the settling period plus 20 s the node must list that reason and the gateway must have sent no eval and stored no score. For a machine without a battery reading (the TypeScript node on Windows) or one where input is made during the run (the PC batch runs a zero-pixel mouse mover). Mock only; with `--ollama-url` it exits 2. | none: it only puts back a default the normal mode relaxes |
| `--expect-idle-lost` | none | `window`, `user_input` | Idle-lost mode (added 2026-11-15): the mock waits `--hang` seconds before each answer, so the eval is still running when an idle condition turns false. `window` gives the node one local-time window (`self_training.windows`) that closes about 150 s after the settling period, rounded up to a whole minute; it runs on any OS. `user_input` keeps `require_no_user_input: true` and, once the eval runs, makes three zero-pixel mouse moves through the Windows API (`mouse_event`, `MOUSEEVENTF_MOVE`, dx = dy = 0); Windows only (elsewhere it exits 2), and nobody may use the machine during the settling period. Checks: the eval is sent and running; it stops (`window`: not before the window closed); the gateway counts it as `aborted`, none `completed`, and stores no score; fewer than 8 generations started; the node log names the outcome `idle_lost`; with `window`, the node then lists `outside_windows`. Mock only, not with `--expect-blocked`. | The mouse move clicks, moves and types nothing; it only resets the system's last-input time. |
| `--hang` | 40 | 20-120 | Idle-lost mode only: seconds the mock waits before each `/api/generate` answer (`MOCK_OLLAMA_HANG_S`). With 8 prompts the eval would last 8 times this, longer than the window. | none |
| `--keep` | off | | Keep the work folder (logs, node file, score file) and print its path. | The folder holds throw-away key files of the run (the enrollment token, the node's and the gateway's own keys). They are valid for that run only; delete the folder when done. |
| `-h`, `--help` | | | Usage. | none |

Environment variables read: `PATH`, and on Windows also `SYSTEMROOT`. The gateway, the node and the mock get an
environment built from scratch, so nothing from your shell (keys, proxy settings) reaches them. On Windows (added
2026-11-12) that environment also carries `SYSTEMROOT`, because Winsock loads its providers from that folder and every
socket call fails without it (`WinError 10106`), and `USERPROFILE`, `APPDATA`, `LOCALAPPDATA`, `TEMP` and `TMP` pointed
into the work folder, as `HOME` is everywhere, so no process writes into your real profile.

Exit codes: `0` every check passed, `1` at least one check failed, `2` setup error (bad flag, no Go toolchain, a
build failed, a process did not start; `--node rust` without `cargo`, `--node cpp` without `cmake`, `--cpp-bin` without
`--node cpp` or naming no file).

Output: one `PASS: ...` or `FAIL: ...` line per check, then `selftrain-e2e (go node): N passed, M failed` (or
`(python node)`, `(typescript node)`, `(rust node)`, `(cpp node)`). A check that does not apply on the platform prints
`SKIP: ...` and the summary ends with `, K skipped`; today that is only the score file's mode check on Windows, where
files are guarded by ACLs, not POSIX mode bits. A skipped check is never counted as passed.

## What it checks

| Step | Check |
|---|---|
| gateway up | self-training on, store empty, default trust filter `trusted`; the score view refuses a request without a key |
| node up | opted in, not idle right after start (`settling`); the gateway sends nothing yet |
| after `--idle-after` | one score row appears, not earlier than the settling period |
| score row | the loaded model's digest and name, trust level `trusted`, 1 run, 8 tasks, 0 to 2 passed, all four categories |
| counters | 1 sent, 1 completed, none in flight; the mock served exactly 8 generations |
| node | the eval's time is booked against `max_minutes_per_day` |
| score file | no prompt, no answer, no node name; mode 0600 (SKIP on Windows) |
| interval | no second eval a few seconds later |
| admin switch | pause shown; resume without the admin key refused (401 or 403); resume shown |
| end | both processes still running |

The mock Ollama echoes the prompt, so the model "fails" every question: 0 of 8 is the expected score (1 or 2 can
happen when the random numbers make the echoed prompt end in the right number). The check proves the wiring and the
counts, not model quality. A real model run belongs in the PC batch: `--ollama-url` with `--model` (added 2026-11-14)
runs the same checks against your own Ollama, where any score from 0 to 8 passes.

## How it is secure

- Everything listens on `127.0.0.1` with ports the script picked as free; the mock is started with
  `MOCK_OLLAMA_HOST=127.0.0.1` (see below). Nothing is reachable from another machine.
- Keys and tokens are made per run with Python's `secrets` (CSPRNG), never printed, and live in a `mkdtemp` folder
  (mode 0700) that is removed at the end unless `--keep` is set (CWE-532, CWE-377).
- Child processes get argument lists, never a shell string (CWE-78), and are always terminated in a `finally`
  block.
- Two node rules are relaxed in the node file the script writes, because a cloud runner cannot report them:
  `never_on_battery: false` (no power-supply reading) and `allow_gpu_with_loaded_models: true` (no GPU figure).
  These are documented node settings; the node's refusal gate, idle check and settling period stay in force.

## Related change: `MOCK_OLLAMA_HOST`

`deploy/mock_ollama.py` (test only) now reads `MOCK_OLLAMA_HOST`: `0.0.0.0` (default, as before: the compose
network reaches it, the port is never published) or `127.0.0.1` (native runs). Any other value exits 2.

## Examples

```
# Basic: about 80 seconds
python3 scripts/selftrain_e2e.py

# Keep the logs for a look afterwards
python3 scripts/selftrain_e2e.py --keep

# The Python node instead of the Go node
python3 scripts/selftrain_e2e.py --node python

# The TypeScript node (once: cd P2P-AI-Nodes/TypeScript && npm ci)
python3 scripts/selftrain_e2e.py --node typescript

# The Rust node (needs cargo; the first build takes a minute or two)
python3 scripts/selftrain_e2e.py --node rust

# The C++ node (needs cmake and a C++17 compiler; the first build takes a few minutes)
python3 scripts/selftrain_e2e.py --node cpp

# The C++ node from a build you made yourself (for example with the dependencies built offline)
python3 scripts/selftrain_e2e.py --node cpp --cpp-bin P2P-AI-Nodes/CPP/build/p2pnode

# Real-model mode: your own Ollama on this machine, a small installed model (loaded and unloaded by the script)
python3 scripts/selftrain_e2e.py --ollama-url http://127.0.0.1:11434 --model qwen2.5:3b --timeout 600

# Blocked mode: the TypeScript node on Windows has no battery reading, so it must stay held
python scripts/selftrain_e2e.py --node typescript --expect-blocked battery_unknown

# Idle-lost mode: the time window closes while the eval runs (any OS, about 5 minutes)
python3 scripts/selftrain_e2e.py --node python --expect-idle-lost window

# Idle-lost mode on Windows: a zero-pixel mouse move while the eval runs
python scripts/selftrain_e2e.py --node go --expect-idle-lost user_input

# Record the run in the test archive (commit the code under test first)
python3 scripts/history_test.py run --area selftrain --kind e2e --title "Idle evaluation jobs, Go gateway with Go node, native" \
  --what "..." --how "..." --by "Design idle-time network self-training" -- python3 scripts/selftrain_e2e.py
```

## Windows

The script runs on Windows with the same flags (added 2026-11-12 for the PC batch). Use `python` from a venv that has
`cryptography` for `--node python`. The binaries it builds get the `.exe` suffix. With `--node cpp` on a PC with MinGW,
build once with CMake and Ninja and pass the binary with `--cpp-bin`.

The test node runs with `require_no_user_input: false` (changed 2026-11-12). On Windows the nodes read the time since
the last keyboard or mouse input, and in PC batch st2 the Go and the Python node never reported idle while the PC was
in use, most likely held in `user_input` (that run did not print the node's reasons; the TypeScript node, which does not
read user input on Windows, passed, and the nodes run later in the batch did turn idle). The rule itself is covered by the node unit tests with fixed
readings; the real Windows reading is not checked by this script any more. When an idle check fails, the check line ends
with the node's own reasons, for example `[node reports: ['user_input']]` (fixed tokens, never free text).

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| exit 2, `the Go toolchain is required` | `go` is not on `PATH` | install Go (the version in the two `go.mod` files) |
| exit 2 after a build error | the checkout does not compile | run `go build ./...` in `P2P-AI-Gateways/Go` and `P2P-AI-Nodes/Go` |
| `FAIL: gateway: a score row appears ...` | the node never turned idle: the machine's load average is at or above its CPU count, or the node stopped | run again on a quiet machine with `--keep` and read `node.log` and the node's `idle_blocked_by` |
| with `--node python`: `FAIL: node: opted in, not idle yet ...` and no score | the Python node did not start; `node.log` (with `--keep`) shows `ModuleNotFoundError: No module named 'cryptography'` | `python3 -m pip install -r P2P-AI-Nodes/Python/requirements.txt`, or run the script with an interpreter that has it |
| exit 2, `--node typescript needs Node.js and npm ci ...` | `node` is not on `PATH`, or the TypeScript compiler is not installed in the checkout | install Node.js 20 or newer, then `npm ci` in `P2P-AI-Nodes/TypeScript` |
| exit 2, `--node rust needs the Rust toolchain (cargo)` | `cargo` is not on `PATH` | install Rust (rustup), then run again |
| exit 2 after a cargo error with `--node rust` | the node does not compile, or `Cargo.lock` does not match `Cargo.toml` (`--locked`) | run `cargo build --locked` in `P2P-AI-Nodes/Rust` and fix what it reports; never drop `--locked` |
| exit 2, `--node cpp needs CMake and a C++17 compiler (or --cpp-bin)` | `cmake` is not on `PATH` | install CMake 3.16+ and a compiler, or build the node yourself and pass `--cpp-bin` |
| exit 2 after a CMake error with `--node cpp` | a dependency download failed or did not match its SHA-256 pin, or the node does not compile | read the printed error; for a download that is blocked, build offline as `P2P-AI-Nodes/CPP/README.md` describes and pass `--cpp-bin`; never remove a pin |
| on Windows: exit 2, `the gateway did not start` or the mock never answers, `WinError 10106` in a log | an older copy of this script that did not pass `SYSTEMROOT` to the children | use the current script |
| `FAIL: node: opted in, not idle yet ... [node reports: [...]]` or `FAIL: gateway: a score row appears ... [node reports: [...]]` | the node is held by the reason shown (for example `cpu_util` on a busy machine, `battery_unknown` where the power source cannot be read) | remove the cause or run on a quieter machine; with `--keep`, read `node.log` |
| exit 2, `--ollama-url (http, loopback, explicit port) and --model ... go together` | one of the two is missing, the URL is not plain loopback http with a port, or the model name has characters outside the pattern | pass both, for example `--ollama-url http://127.0.0.1:11434 --model qwen2.5:3b` |
| exit 2, `the model ... is not installed in that Ollama` | the model is not in `ollama list` | `ollama pull NAME` yourself first; the script never pulls |
| exit 2, `another model is loaded in that Ollama` | something else uses that Ollama right now | wait, or unload it (`ollama stop NAME`) if it is yours, then run again |
| real-model mode: `FAIL: gateway: a score row appears ...` with no reason shown | eight generations took longer than `--timeout` (a CPU-only machine with a large model) | a smaller model, or `--timeout 900` |
| `FAIL: backend: exactly 8 generations were run` | another process used the same mock (should not happen: ports are per run) | run again |

## Test evidence

See section 12 of the feature page for the archived runs.
