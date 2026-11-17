# Web search and documentation lookup (`web_search`, `docs_lookup`)

Experimental, off by default. Step 6 of [node-net-compose-desktop-design.md](node-net-compose-desktop-design.md)
(requested by Pheonix on 2026-11-11: volunteer nodes that can search, with Context7). Built 2026-11-17.

## 1. Overview
A model working in a project often needs to find a page before it can read it with `web_fetch`, or to read current
documentation of a library. Two Go gateway tools do that:

* **`web_search {query, max_chars?}`**: searches with the provider the gateway operator chose and returns the results
  page as text with its links (at most 40).
* **`docs_lookup {library, topic?, max_chars?}`**: asks the documentation service the operator chose (for example
  Context7) for a library's documentation.

The offline `lookup_docs` tool ([offline-docs.md](offline-docs.md)) stays the first choice where it is enough.

## 2. How it works
Each call is a `web_fetch` of an address the gateway builds from the operator's template. Nothing new runs on the
volunteer's machine: the same web runner and egress proxy fetch the page.

```mermaid
flowchart LR
  M[model or client] -- "web_search {query}" --> G[Go gateway]
  G -- "fills GATEWAY_NET_SEARCH_URL, escapes the query" --> G
  G -- "signed web_fetch {url, links: true}" --> N[approved node]
  N --> W[web runner] --> P[egress proxy] --> S[(search provider)]
  S --> P --> W --> N -- "page text + links" --> G -- "untrusted result + notice" --> M
```

* Code: `P2P-AI-Gateways/Go/internal/gateway/net_lookup.go` (tools, templates, checks), reusing `netCommand` and
  `netResultView` from `net_tools.go`.
* Toolkits: `web-search` and `docs-lookup` 0.1.0 (`deploy/toolkits/web-search.json`, `docs-lookup.json`), class
  `net`, approval `new_host`. Each has its own gate, so a gateway can offer one without the other.
* `{query}` and `{topic}` are always query parameters (`url.QueryEscape`); `{library}` may be a path (each segment
  `url.PathEscape`d, `.` and `..` refused) or a query parameter.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Tool on by accident | Offered only when `GATEWAY_NET_TOOLS` is `admin`/`all` **and** the template is set; otherwise not listed, not nameable in runs, refused | NIST CM-7, AC-3 |
| Caller changes the host, adds parameters, climbs the path | Allow-listed argument names and shapes; values escaped for their place; `.`/`..` segments refused; every filled-in address passes `netCheckURL` | CWE-20, CWE-22, CWE-74, CWE-918 |
| Operator template points somewhere unsafe | Checked at start: `https://`, public host, default port, no user name, no fragment, each placeholder once and not in the host; start-up stops otherwise | CWE-636, CWE-918 |
| Project data sent out inside a query (exfiltration) | In agent runs the first call per run to the provider's host waits for the owner unless the host is on `GATEWAY_NET_ALLOWED_HOSTS`; the tool descriptions say the words go to a third party; a run holding web content gets no automatic approvals (as for `web_fetch`) | OWASP LLM01, LLM06; design A.6 |
| Prompt injection in results | Results are `untrusted: true`, carry the notice, are bounded like `web_fetch` | OWASP LLM01, LLM05 |
| Secrets on volunteer machines | No headers, body or API keys can be configured, so providers that need a key in a header are not supported and no key reaches a node | CWE-522 |
| LAN access | Unchanged: the web runner reaches nothing but the egress proxy, which refuses private, local and metadata addresses | NIST SC-7 |
| Logs | The call's log line names key, project, tool and outcome, never the query | CWE-532 |

## 4. How to use it
1. Turn on the internet tools as for `web_fetch` ([web-fetch.md](web-fetch.md)): `GATEWAY_NET_TOOLS=admin` (or
   `all`), `GATEWAY_NODE_LISTEN`, `GATEWAY_WORKSPACE_TOOLS=true`, and a volunteer node with the web runner.
2. Choose providers (examples; check each provider's terms yourself):
   ```
   GATEWAY_NET_SEARCH_URL=https://html.duckduckgo.com/html/?q={query}
   # or your own SearXNG: https://searx.example.org/search?q={query}
   GATEWAY_NET_DOCS_URL=https://context7.com/api/v1/{library}?type=txt&topic={topic}
   # optional: let runs use them without asking each time
   GATEWAY_NET_ALLOWED_HOSTS=html.duckduckgo.com,context7.com
   ```
   The volunteer's egress proxy must also allow these hosts (`P2P_NODE_NET_TOOLS=open`, or the hosts on its `docs`
   list).
3. Call them:
   ```
   curl -sS -X POST "$GW/v1/projects/$PID/workspace/tools/web_search" -H "Authorization: Bearer $KEY" \
     -H 'content-type: application/json' -d '{"arguments":{"query":"python json dump indent"}}'
   curl -sS -X POST "$GW/v1/projects/$PID/workspace/tools/docs_lookup" -H "Authorization: Bearer $KEY" \
     -H 'content-type: application/json' -d '{"arguments":{"library":"/psf/requests","topic":"timeouts"}}'
   ```
   In agent runs name them in `tools` like any tool.

## 5. Dependencies
None added: Go standard library only. The providers are third-party services chosen by the operator; their terms
and licences are the operator's to accept (not verified by the project, 2026-11-17).

## 6. Limitations and known risks
* Providers that need an API key in a header (Brave Search API, Ollama web search) are not supported by design. Use a
  self-hosted SearXNG, a keyless HTML page, or a provider that takes everything in the URL.
* A key placed in a template's query string would travel to the node and the provider in clear inside the signed
  command: **do not put secrets in the template.**
* Result quality depends on the provider's HTML; JSON answers (SearXNG `format=json`) come back as text, which a
  model reads fine but which has no `links`.
* Not tested against the live providers from the cloud (the cloud session has no volunteer web runner path to the
  internet); the PC run of the web runner covers the fetch path.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| Start-up stops with `GATEWAY_NET_SEARCH_URL must hold {query} exactly once` | Put `{query}` once, after `?` |
| `... needs GATEWAY_NET_TOOLS` | Set `GATEWAY_NET_TOOLS=admin` or `all` |
| Tool not listed | Template empty, or `GATEWAY_NET_TOOLS=off` |
| `409 net_unavailable` | No approved node with a web runner is online for this key |
| `refused` in the result | The volunteer's egress proxy does not allow the provider's host |

## 8. Test evidence
Gateway unit and route tests `TestNetLookup*` (`net_lookup_test.go`), in the full gateway package run
([run](../../HistoryTest/runs/2026-11-17_091331Z_gateway_bee8953/RUN.md), pass).
