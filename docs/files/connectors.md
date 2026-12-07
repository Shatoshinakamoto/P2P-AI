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
      "mcp_url": "https://api.githubcopilot.com/mcp/readonly",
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
| `id` | string | yes | `[a-z][a-z0-9-]{1,31}`, unique | Name in routes and tool names (`<id>__<tool>`, `-` as `_`) |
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

The project ships one example, `deploy/connectors/github.example.json` (CN3). It is not read by default: copy it,
put your own client id in it and point `GATEWAY_CONNECTORS_FILE` at the copy. Each operator adds their own entries and
records the reason and date for each one in their own change log.

| Entry / value | Why it is there | Requested by, date |
|---|---|---|
| `id: github` | First connector of ADR-058 (choice C1: GitHub first) | Maintainer, 2026-12-07 |
| `mcp_url: https://api.githubcopilot.com/mcp/readonly` | GitHub's remote MCP server in read-only mode: the server itself offers no write tools, in addition to the gateway's `read_only`. Its RFC 9728 metadata names this exact address as the resource (checked 2026-12-07) | Gateway design (defence in depth), 2026-12-07 |
| `client_secret_file` | GitHub OAuth apps need the client secret at the token endpoint, with PKCE on top | GitHub OAuth app rules, 2026-12-07 |
| `scopes: repo, read:org` | `repo` is the only GitHub scope that lets a token read private repositories; `read:org` lists organisation repositories. GitHub has no read-only scope for private repositories, so the read-only address and `read_only` are what keep it read-only (see risks) | ADR-058 C1, 2026-12-07 |
| `tools` / `read_tools` | The read tools of GitHub's `repos`, `issues` and `pull_requests` toolsets (names of github-mcp-server v2, where `issue_read` and `pull_request_read` group several reads) | ADR-058 s2.7, 2026-12-07 |
| `read_only: true` | Only read tools are offered (C3 writes come later) | ADR-058, 2026-12-07 |

### GitHub setup

1. On GitHub: **Settings > Developer settings > OAuth Apps > New OAuth App**. Homepage: your gateway's address.
   Authorization callback URL: exactly `GATEWAY_CONNECTOR_CALLBACK_URL`
   (`https://<your gateway>/v1/connectors/oauth/callback`).
2. Copy the client id into the file. Generate a client secret and write it to the `client_secret_file` path,
   owner-only (`umask 077`), readable by the gateway user only. Never put it in the JSON.
3. Start the gateway with `GATEWAY_CONNECTORS=all` (or `admin`) and the other connector settings
   ([features/chat-connectors.md](../features/chat-connectors.md#4-how-to-use-it)).
4. As a key holder: `POST /v1/connectors/github/connect`, open `authorize_url`, agree. Then
   `GET /v1/connectors/github/tools` shows the tools a run gets.

GitHub's authorization server publishes RFC 8414 metadata at
`https://github.com/.well-known/oauth-authorization-server/login/oauth` (issuer `https://github.com/login/oauth`,
PKCE S256, `iss` in responses; public preview). It names no token auth methods, so the gateway uses
`client_secret_basic` (the RFC 8414 default), and no revocation endpoint, so **Disconnect deletes the token here
only**: revoke it at GitHub under **Settings > Applications > Authorized OAuth Apps** as well.

## Changing it safely

- Add an entry only for a service you trust with your users' data. Check the scopes in the service's own docs.
- Prefer `read_only: true` and a short `tools` list. Writes come in a later phase.
- Restart the gateway after a change. Removing an entry stops new sign-ins and calls at once. Stored sign-ins of a
  removed entry stay sealed in the store until the key holder disconnects or the store is cleared.
- Approver: the gateway operator.

## Risks of misconfiguring it

- GitHub: the `repo` scope lets the token itself write to every repository the person can write to. The gateway
  only uses it against the read-only MCP address with read tools, but a stolen token is not limited that way
  (accepted risk, mitigated by sealing, revoke at GitHub, and connectors off by default). A GitHub App with
  fine-grained, read-only permissions would narrow this and is a later option.

- Broad scopes give every signed-in key more access at the service than needed.
- A `mcp_url` you do not control may log what users send to it.
- Listing a service that does not support PKCE S256 makes every sign-in fail. The gateway refuses it: this is by
  design.
