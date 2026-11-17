# `scripts/python_node_delta_e2e.py`

Real-stack check of `workspace_delta` (`delta_v1`) on the Python node, the node TandemForge embeds
([../features/node-workspace-sync.md](../features/node-workspace-sync.md#python-node),
[../features/tandemforge-interop.md](../features/tandemforge-interop.md)). It runs this checkout's Go gateway and the
Python node (`python3 -m p2pnode`) on loopback. Added 2026-11-17.

## Synopsis

```
python3 scripts/python_node_delta_e2e.py [--python PY] [--tools [--node NODE]] [--keep]
```

Needs Go and Python 3.10+ with the Python node's requirements (`P2P-AI-Nodes/Python/requirements.txt`) in `--python`.
Linux, macOS or Windows (Windows checked 2026-11-17 with `--tools`). It needs no Docker and no sandbox runner, and runs as a normal user. Do not use `sudo`.

## Options

| Option | Argument | Default | What it does |
|---|---|---|---|
| `--python` | interpreter | this Python | The Python that runs the node (needs its requirements) |
| `--tools` | none | off | Also run the node's workspace tools (`tools_v1`, added 2026-11-17): the node gets `mcp_host` on, the gateway `GATEWAY_WORKSPACE_TOOLS=true`, and step 4 uses the tools |
| `--node` | path | `node` on `PATH`, resolved to an absolute path | The Node.js 22.13+ binary for `--tools`. The node itself is given the absolute path and never searches `PATH` |
| `--keep` | none | off | Keep the work folder (logs, the node's copy) |
| `-h`, `--help` | none | | Print the help |

The script reads no environment variable. The node gets `PYTHONPATH` (the node's folder), and the mock Ollama gets
its `MOCK_OLLAMA_*` settings. Security of `--keep`: the work folder (0700) keeps the run's throw-away admin key,
enrollment token, node key and gateway key until you delete it. They are valid only for that run's loopback gateway.

## What it does

1. Builds the gateway into a private `mkdtemp` folder.
2. Starts the test-only mock Ollama, which the node needs as a model backend. Then it starts the gateway with
   `GATEWAY_WORKSPACE_SYNC=true`, and the Python node with `workspace_root` in the work folder. Everything listens on
   127.0.0.1.
3. Creates a throw-away key and a project with three files, and copies the project to the node.
4. Edits the copy on the node's disk, as a workspace tool or job would: it changes one file, adds one and deletes one.
   With `--tools` it does this through the gateway instead (`POST /v1/projects/{id}/workspace/tools/{tool}` with
   `write_file` and `delete_path`), after checking that the gateway lists the node's tools, that `read_file` returns
   the file marked `untrusted`, and that `../node.json` is refused (400). Then it checks the copy on disk.
5. Checks the delta:
   - `POST /v1/projects/{id}/workspace/sync/delta` is accepted. The gateway accepts it only from a node that
     advertises `delta_v1`.
   - The delta is `committed`.
   - The project now lists exactly the edited, added and kept files, with the node's content.
   - The gateway copies the new version back to the node.
   - A second delta answers `unchanged`.
   - The node's log holds ids and counts, and no key.
6. Prints `SUMMARY: N passed, M failed`, stops everything and removes the folder (unless `--keep`).

## Exit codes and output

The exit code is `0` when every check passed, `1` when a check failed and `2` for a setup error (a failed build, or
a part that did not start). The output is `PASS:` and `FAIL:` lines with short details, then the summary line. A
failed copy prints the gateway's sync state (for example `manifest_mismatch`).

## Examples

```
# Basic.
python3 scripts/python_node_delta_e2e.py

# With a virtualenv that has the node's requirements, keeping the logs.
python3 scripts/python_node_delta_e2e.py --python ~/venvs/p2pnode/bin/python --keep

# Make the changes with the node's workspace tools (needs Node.js 22.13+).
python3 scripts/python_node_delta_e2e.py --tools --node /usr/local/bin/node
```

## Security

- Every listener is on loopback with an ephemeral port.
- Keys are generated per run (CSPRNG) and never printed.
- Children get argument lists, never a shell (CWE-78), and an environment built from scratch (CWE-526).
- Editing the copy directly stands in for a workspace tool. The copy is the input the node must distrust, and the
  gateway re-hashes every uploaded file.
