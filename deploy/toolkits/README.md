# deploy/toolkits: the MCP toolkit registry

One JSON file per toolkit that the gateway can offer to agents and the MCP endpoint: what the toolkit does, its tools,
what it needs on a node, and its status. The gateway reads this folder by path, so the files stay here.
Format and every entry: [mcp-toolkits](../../docs/files/mcp-toolkits.md). Real-run check:
[smoke-toolkits](../../docs/commands/smoke-toolkits.md).

| File | Toolkit |
|---|---|
| `code-nav.json` | Code navigation for small models, such as `find_definition` |
| `dc-upstream.json` | Opt-in: read-only tools of the real Desktop Commander server, on its own runner image |
| `compose-lab.json` | Safety checks on a project's Compose files (`compose_check`) |
| `compose-test.json` | Run a safe Compose file on a volunteer's Docker behind its compose broker (`compose_up_test`) |
| `context-pool.json` | Search the chunks of a project's context pool on the gateway |
| `edit.json` | Edits for agent runs, such as `replace_in_file` |
| `exec-sandbox.json` | Run one command (an argument list, never a shell string), a short program, the tests or only the failed tests again, in the sandbox |
| `fs-workspace.json` | File tools confined to one workspace folder on the node |
| `git.json` | Read-only git views of the project copy: status, diff, log |
| `offline-docs.json` | Reference documentation without the internet (`lookup_docs`) |
| `orchestration.json` | Helps a model plan its tool use and pick an environment |
| `os-linux.json`, `os-windows.json` | Read-only OS tools for the Linux and Windows sandbox environments |
| `commit.json` | Save an agent's work with a commit message as a named checkpoint, optionally as a patch for `git am` |
| `quality.json` | Code diagnostics and format checks without running the code |
| `shell-session.json` | Long-running processes in the sandbox runner |
| `task-board.json` | A small shared task board per project |
| `web.json` | `web_fetch` through the node's web runner and egress proxy |
| `web-search.json` | `web_search` with the operator's search provider (a `web_fetch` of `GATEWAY_NET_SEARCH_URL`) |
| `docs-lookup.json` | `docs_lookup` with the operator's documentation service, e.g. Context7 (`GATEWAY_NET_DOCS_URL`) |

Add or change a toolkit through a reviewed pull request, and update the docs page above with the reason and date.
