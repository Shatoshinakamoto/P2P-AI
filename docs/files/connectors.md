# Connector allow-list (`GATEWAY_CONNECTORS_FILE`)

**What it is:** the operator's list of remote MCP servers that key holders may sign in to (ADR-058,
[features/chat-connectors.md](../features/chat-connectors.md)). Only listed connectors exist. A key holder cannot
add an address. The Go gateway reads the file once at start-up (`connectors.go`). A file that is missing, larger than
256 KiB, not valid, or that has an unknown key stops start-up (fail closed).

**Where it lives:** any path the gateway user can read, named by `GATEWAY_CONNECTORS_FILE`. Keep it under change
control with the rest of the gateway configuration.

## Format

```json
{
  "connectors": [
    {
      "id": "github",
      "name": "GitHub",
      "mcp_url": "https://api.githubcopilot.com/mcp/",
      "client_id": "<OAuth app client id>",
      "client_secret_file": "/run/secrets/github-oauth-secret",
      "scopes": ["<scope from the service's docs>"],
      "tools": ["get_issue", "list_issues", "get_pull_request"],
      "read_tools": ["get_issue", "list_issues", "get_pull_request"],
      "read_only": true,
      "max_result_bytes": 65536
    }
  ]
}
```

| Key | Type | Required | Rules | Meaning and security impact |
|---|---|---|---|---|
| `id` | string | yes | `[a-z][a-z0-9-]{1,31}`, unique | Name in routes and tool names (`<id>.<tool>`) |
| `name` | string | yes | 1-64 characters, no control characters | Shown to people |
| `mcp_url` | string | yes | `https://`, public host, no user info or fragment, at most 2048 bytes | The MCP server and the OAuth resource (RFC 8707): tokens are asked for this address only. The resolved address is checked again at connect time (CWE-918) |
| `client_id` | string | one of the two | at most 256 visible characters | A client registered with the service |
| `client_id_metadata_url` | string | one of the two | `https://` with a path | This gateway's Client ID Metadata Document; used instead of `client_id` when the service supports it |
| `client_secret_file` | path | no | a file of at most 4 KiB | For services that need a confidential client. **Security:** a file, never in this JSON; owner-only (CWE-798) |
| `scopes` | list | no | at most 32 OAuth scope tokens | The most a sign-in may ask for. The request asks only for the overlap with what the server names (least privilege, NIST AC-6) |
| `tools` | list | no | at most 128 unique names | Tools offered in agent runs (CN2), named `<id>__<tool>` for the model. Empty = none. Tools the service does not offer are skipped |
| `read_tools` | list | no | each must be in `tools` | Tools the operator classes as read-only. A tool counts as read only when it is listed here **and** the server marks it `readOnlyHint`; reads may skip a repeated approval (`reads_once`), writes never do |
| `read_only` | bool | no (default `true`) | | When true, only `read_tools` are offered |
| `max_result_bytes` | int | no (default 65536) | 1024 to 1048576 | Most bytes of one tool result passed on (CWE-400). In agent runs at most 40 KiB per call reach the model |

The ids `settings` and `oauth` are reserved (route words of `/v1/connectors/...`) and refused at start-up.

## Entries

The project ships no file. The example entry above (GitHub, read-only) was named in the design that the maintainer
accepted on 2026-12-07 (ADR-058, choice C1: GitHub first). Each operator adds their own entries and records the reason
and date for each one in their own change log.

## Changing it safely

- Add an entry only for a service you trust with your users' data. Check the scopes in the service's own docs.
- Prefer `read_only: true` and a short `tools` list. Writes come in a later phase.
- Restart the gateway after a change. Removing an entry stops new sign-ins and calls at once. Stored sign-ins of a
  removed entry stay sealed in the store until the key holder disconnects or the store is cleared.
- Approver: the gateway operator.

## Risks of misconfiguring it

- Broad scopes give every signed-in key more access at the service than needed.
- A `mcp_url` you do not control may log what users send to it.
- Listing a service that does not support PKCE S256 makes every sign-in fail. The gateway refuses it: this is by
  design.
