# `deploy/smoke_web.py` - real-stack check of web fetch

**Purpose.** The gateway's Go tests use a fake node, and the `web-check` of `deploy/compose.egress.yml` plays the gateway itself. This script drives the REAL chain of the main stack through the gateway's public API: the gateway signs a `web_fetch` command, the Go node forwards it to the web runner's socket, the runner fetches the page through the egress proxy, and the answer comes back as untrusted text ([features/web-fetch.md](../features/web-fetch.md)).

**Synopsis.** On the compose stack: `docker compose -f deploy/compose.yml --env-file deploy/.env --profile web --profile webtest run --rm --build web-e2e`. From the host: `SMOKE_GATEWAY=http://127.0.0.1:8080 GATEWAY_ADMIN_KEY=... python3 deploy/smoke_web.py`. It needs no privileges and talks only to `SMOKE_GATEWAY`. It exits 0 when every check passed, 1 when one failed, and 2 without `GATEWAY_ADMIN_KEY`. Output is one line per check (`PASS`, `FAIL`, `SKIP`), a short excerpt of the fetched page, and a final count.

## What it checks
1. It creates two throw-away keys, one with role `admin` and one with role `user`, and a project for each.
2. With `SMOKE_NET_TOOLS=off`, `web_fetch` is not listed and every call is refused with 403 `net_not_allowed`. The other checks are then skipped.
3. `web_fetch` becomes `available` in the admin key's tool list, with `access: "net"`, within `SMOKE_WAIT_S`. This means the node reports a confined web runner. `GET /v1/toolkits` lists `web` with kind `net` and approval `new_host`.
4. The switch per role. With `admin`, the user key sees `allowed: false` and a call is refused (403 `net_not_allowed`). With `all`, the user key is allowed.
5. Unless `SMOKE_WEB_ALLOWED_URL` is `-`:
   - the page arrives with status 200, `untrusted: true`, the notice, a peer name and at least 200 bytes of text;
   - `links: true` returns between 1 and 40 links, all `http(s)`;
   - `max_chars: 500` cuts the text and sets `truncated`.
6. The gateway refuses addresses that are private or local by their form with 400 `invalid_request` before any node is asked: `192.168.1.1`, `127.0.0.1`, `169.254.169.254`, `localhost`, `.local`, `[::1]`, a user name, a non-default port, `file:`. It also refuses an unknown argument and a missing `url`.
7. In proxy mode `docs`, an unlisted host (`SMOKE_WEB_UNLISTED_URL`) comes back as a page error with code `refused`. With `SMOKE_WEB_PRIVATE_URL` set, a public name that resolves to a private address is `refused` too.
8. Chat completions with `p2p.tools: ["web_fetch"]` answer 400. This check is skipped when agent runs are off.
9. With `SMOKE_MODEL`, an agent run with `web_fetch` starts. Its first request to a new host waits for an approval with `access: "net"`. If `SMOKE_AUTO_APPROVE=1`, the check approves it, and the run must then hold `web_content` with the host in `net_hosts`. Otherwise the check rejects it, and the run must hold no web content. Either way the run must end.

## Environment
| Variable | Default | Meaning / security effect |
|---|---|---|
| `SMOKE_GATEWAY` | `http://gateway:8080` | Gateway to test; the only host contacted. |
| `GATEWAY_ADMIN_KEY` | required | Makes and deletes the throw-away keys. Never printed. |
| `SMOKE_NET_TOOLS` | `off` | The gateway's `GATEWAY_NET_TOOLS` (`off`, `admin`, `all`); compose passes the same value. |
| `SMOKE_EGRESS_MODE` | `docs` | The proxy's `P2P_EGRESS_MODE`; the unlisted-host check runs in `docs` only. |
| `SMOKE_WEB_ALLOWED_URL` | `https://docs.python.org/3/` | A page the proxy allows. `-` skips the page checks (no internet). |
| `SMOKE_WEB_UNLISTED_URL` | `https://example.com/` | A host the `docs` list does not hold. `-` skips the check. |
| `SMOKE_WEB_PRIVATE_URL` | empty | A public name that resolves to a private address, for example `https://192.168.1.1.nip.io/`. Empty skips the check. |
| `SMOKE_MODEL` | empty | A model the node serves; empty skips the agent run. |
| `SMOKE_AUTO_APPROVE` | `0` | `1` approves the new host without a person. **INSECURE - DEV ONLY**, throw-away stacks only. |
| `SMOKE_WAIT_S` | `120` | How long to wait for the node to report the web runner. |
| `SMOKE_RUN_TIMEOUT_S` | `600` | Wait limit for each phase of the agent run. |

The stack needs the `web` profile, `NODE_LANG=go` and `P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock`. The gateway needs `GATEWAY_NET_TOOLS`, `GATEWAY_WORKSPACE_SYNC=true` and `GATEWAY_WORKSPACE_TOOLS=true`, plus `GATEWAY_AGENT_RUNS=true` for checks 8 and 9.

## Run
```sh
python deploy/generate_env.py
export NODE_LANG=go P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock GATEWAY_NET_TOOLS=admin \
  GATEWAY_WORKSPACE_SYNC=true GATEWAY_WORKSPACE_TOOLS=true GATEWAY_AGENT_RUNS=true
docker compose -f deploy/compose.yml --env-file deploy/.env --profile web up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile web --profile webtest run --rm --build web-e2e
# The gateway's log must not hold a fetched address (it logs key, project, tool and outcome only):
docker compose -f deploy/compose.yml --env-file deploy/.env logs gateway | grep -c 'docs.python.org'   # expect 0
docker compose -f deploy/compose.yml --env-file deploy/.env --profile web --profile webtest down -v
```

On Windows (cmd), use `set NAME=value` for each variable instead of `export`. For the open mode, add `P2P_EGRESS_MODE=open SMOKE_WEB_PRIVATE_URL=https://192.168.1.1.nip.io/`. With a real model, set `P2P_NODE_OLLAMA_URL`, `P2P_MODEL`, `SMOKE_MODEL` and (throw-away stack only) `SMOKE_AUTO_APPROVE=1`.

## Limitations and troubleshooting
- 429 answers and 503 `busy` are retried up to 20 times, 1.5 s apart.
- The page checks need the internet. Behind a TLS-inspecting proxy, every `https` page is `unreachable` until the `web` service trusts that proxy's CA file (an override that sets `SSL_CERT_FILE`). There is no switch to turn verification off.
- `web_fetch becomes available ... FAIL`: `NODE_LANG` is not `go`, `P2P_NODE_WEB_SOCKET` is empty, or `web` is not healthy. Exit 2 in `docker compose logs web` means the runner found a default route.
- The MCP endpoint is not checked here. The Go tests show that `web_fetch` is never offered in MCP sessions.
- Dependencies: Python standard library only.
