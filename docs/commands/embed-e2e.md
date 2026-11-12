# scripts/embed_e2e.py

Native end-to-end check of embeddings on an attached node (NODE-SPEC 3.2 "Embeddings",
[../features/gateway-api-routes.md](../features/gateway-api-routes.md) section 2.4). Added 2026-11-12 with the
`embed` command in the Go node and the Go gateway.

It builds the Go gateway and a node from the checkout (the same builds as [selftrain-e2e.md](selftrain-e2e.md),
shared code in `scripts/selftrain_e2e.py`), starts them with the test-only mock Ollama as plain processes on loopback,
and then:

1. waits until the node is online and serves `mock-embed:1b`;
2. creates a user key and checks that `GET /v1/models/mock-embed:1b` says `p2p.embeddings: true` (the node lists
   `embed_v1`);
3. calls `POST /v1/embeddings` (two inputs, `dimensions: 5`), `POST /api/embed` (`truncate`, `options.num_ctx`) and
   `POST /api/embeddings`, and compares the vectors with the mock's fixed answer `[len(input), 0.5, -1, 0, ...]`;
4. calls `POST /api/show` (added 2026-11-12, NODE-SPEC 3.2 "Model metadata"): with a node that lists `model_info_v1`
   (`MODEL_INFO_NODES` in the script; the Go and Python nodes so far) the answer holds the mock's family, context length and
   capabilities; with any other node it is the minimal answer. Either way it never holds the mock's modelfile,
   template, licence or tokenizer data;
5. checks that a model no node serves is refused, and that no input text appears in the gateway, node or mock logs.

The vectors travel as float32 from the node (`vectors_b64`) and are unpacked by the gateway, so equal values prove
the whole path. Checked 2026-11-12 in the cloud with all five nodes (Go, Python, TypeScript, Rust and C++): 9 of 9
each; with the `/api/show` check, 10 of 10 with the Go and Python nodes (both give metadata since the Python node has
`model_info`).

```
python3 scripts/embed_e2e.py [--node go|python|typescript|rust|cpp] [--cpp-bin FILE] [--keep]
```

| Flag | Default | Allowed | What it does | Security |
|---|---|---|---|---|
| `--node` | `go` | `go`, `python`, `typescript`, `rust`, `cpp` | Which node runs against the Go gateway; built exactly as in selftrain-e2e. | none |
| `--cpp-bin` | none | a file | With `--node cpp`: run this already built `p2pnode` binary instead of building one. | Give it a binary you built from this checkout. |
| `--keep` | off | | Keep the work folder (logs, configs) and print its path. | It holds throw-away keys of the run; delete it when done. |
| `-h`, `--help` | | | Usage. | none |

Needs: Python 3.9+ and the Go toolchain; per `--node` the same as selftrain-e2e. No root, no Docker, loopback only.

Environment variables read: `PATH` (and `SYSTEMROOT` on Windows). Every child gets an environment built from scratch
(`child_env`), so no key or proxy setting from your shell reaches it.

Exit codes: `0` every check passed, `1` a check failed, `2` setup error (build failure, a process did not start).

Output: `PASS:`/`FAIL:` lines and `embed-e2e (<node> node): N passed, M failed`.

Examples:

```
python3 scripts/embed_e2e.py                     # Go node
python3 scripts/embed_e2e.py --node go --keep    # keep the logs
python3 scripts/embed_e2e.py --node cpp --cpp-bin build/p2pnode
```

## Security
- Loopback only, ephemeral ports; keys and tokens per run from a CSPRNG, never printed (CWE-532), in a 0700 folder
  removed afterwards unless `--keep`.
- Argument lists, never a shell (CWE-78); children terminated in a `finally` block.
- The mock's `/api/embed` bounds its inputs (1-256) and dimensions (3-4096); it binds only `0.0.0.0` or `127.0.0.1`.

## Limitations
- The vectors are fixed stand-ins; a real embedding model checks Ollama's own behaviour too.

## Troubleshooting
- `the model offers embeddings` fails: the node does not list `embed_v1` (a TypeScript, Rust or C++ node, or an old build).
- `the node attached ...` fails: run with `--keep` and read `node.log` and `gateway.log`.
