# TypeScript client library (`p2pai-client`)

## 1. Overview
`P2P-AI-Clients/TypeScript` is the TypeScript client of the gateway API for Node.js 20+ programs, the second client
SDK after Go ([client-sdk-go.md](client-sdk-go.md)). It has the same coverage and the same security rules as the Go
library, and no runtime dependencies (only Node.js built-ins).

| Area | Methods | Gateway routes |
|---|---|---|
| Health and models | `health`, `models`, `model` | `GET /health`, `GET /v1/models`, `GET /v1/models/{id}` |
| Chat | `chat`, `chatStream` (an async iterator of chunks) | `POST /v1/chat/completions` (JSON or SSE) |
| Embeddings | `embeddings` | `POST /v1/embeddings` |
| Usage and jobs | `usage`, `job` | `GET /v1/usage`, `GET /v1/jobs/{id}` |
| Files | `uploadFile` (Buffer or stream), `files`, `file`, `downloadFile` (to a Writable), `deleteFile` | `/v1/files...` |
| Projects | `createProject`, `projects`, `project`, `deleteProject` | `/v1/projects`, `/v1/projects/{id}` |
| Sandbox runs | `run` | `POST /v1/runs` ([sandbox-runner.md](sandbox-runner.md)) |
| Anything else | `raw` | any clean `/v1/...` path |

It is for servers, scripts and tools. The browser app has its own server-side calls ([api/web.md](../api/web.md)) and
should not hold a gateway key in the browser.

## 2. How it works
```mermaid
flowchart LR
  app[Node.js program] -->|new Client: URL, key, options| c[Client]
  c -->|checks: https or loopback, key format, id allow-list| c
  c -->|node:https, TLS 1.2+, verified, Bearer key, no redirects| gw[Gateway]
  gw -->|JSON, or SSE| c
  c -->|bounded read, typed result or APIError| app
```

* The constructor checks the URL, key and options before any connection and creates one keep-alive agent:
  `https.Agent({minVersion: "TLSv1.2", rejectUnauthorized: true, ca})`. `rejectUnauthorized` is fixed; no option
  changes it.
* It uses `node:https` / `node:http`, not `fetch`: they take a CA and a minimum TLS version per agent, and never
  follow redirects. A 3xx answer becomes an `APIError` ("redirect refused").
* Calls that are not streams run under `timeoutMs` (default 5 minutes) through an `AbortSignal`, combined with the
  caller's `signal`. Streams run until the caller's signal ends, `[DONE]`, an error event, or a `break` out of the
  loop (which closes the connection).
* JSON answers are read up to `maxResponseBytes` (16 MiB); error bodies up to 64 KiB; SSE lines up to 1 MiB;
  downloads up to `maxDownloadBytes` (1 GiB), with the length and the SHA-256 ETag checked.
* `chat` merges `extra` first and the typed fields after, so `extra` cannot change the model, messages or `stream`.
* `uploadFile` builds the multipart body itself with a random boundary (`crypto.randomBytes`), streaming a `Readable`
  through a `PassThrough` without holding it in memory.

## 3. How it is secure
The threat model is the Go library's ([client-sdk-go.md](client-sdk-go.md#3-how-it-is-secure)): an untrusted network
and gateway, redirects to another host, and log or terminal readers.

| Threat | Control | Standard |
|---|---|---|
| Key and prompts read on the network | https required; plain http only to 127.0.0.0/8, ::1 or localhost, or with `allowInsecureHttp` (DEV ONLY) | CWE-319, NIST SC-8 |
| A forged certificate | `rejectUnauthorized: true` always; a CA file replaces the roots | CWE-295, NIST SC-13 |
| Old TLS | `minVersion: "TLSv1.2"` (Node's OpenSSL also refuses TLS 1.1 at its default security level; a test shows the refusal) | NIST SP 800-52r2 |
| The key sent elsewhere by a redirect | node:https does not follow redirects; a 3xx is an error | CWE-601 |
| Header injection | key: printable ASCII without spaces, at most 512 bytes; user agent without control characters | CWE-113 |
| Path injection | ids allow-listed (`[A-Za-z0-9_-]{1,128}`), model names allow-listed and encoded per segment; `raw` takes clean `/v1` paths only; nothing is sent for a bad id | CWE-22, CWE-74 |
| Multipart field injection | file name is the base name, without `"` or control characters; random boundary | CWE-93, CWE-73 |
| Memory exhaustion | every answer, error body, SSE line and download capped | CWE-400, CWE-770 |
| A cut or altered download | length and SHA-256 ETag checked | CWE-345 |
| Log or terminal forgery | control characters removed from the gateway's message, code, type and request id | CWE-117, CWE-150 |
| The key in logs | a private class field (`#key`); `toString()` and `util.inspect` print the URL only; no error holds it | CWE-532, CWE-209 |
| `extra` changing typed fields | typed fields win | CWE-915 |

Mutation checks (2026-11-12): turning off certificate verification, allowing http off loopback, dropping the
response cap, the digest check, the typed-field merge, the id check or the SSE line cap, and accepting 3xx as success
each fail a unit test. Lowering `minVersion` to TLS 1.0 does not, because Node's OpenSSL refuses TLS 1.1 on its own;
the setting stays as the explicit rule.

## 4. How to use it
Build and test (inside the repository; the package is not published yet):

```sh
cd P2P-AI-Clients/TypeScript
npm ci && npm test          # typescript 5.9.3 and @types/node 22.20.5, pinned exactly in package-lock.json
npm run build               # dist/src/index.js and .d.ts
```

Use it from another package with a file dependency: `"p2pai-client": "file:../P2P-AI/P2P-AI-Clients/TypeScript"`.

```ts
import { readFileSync } from "node:fs";
import { APIError, Client } from "p2pai-client";

// SECURITY: the key comes from a 0600 file or a secrets manager, never from source code (CWE-798).
const key = readFileSync(process.env.P2P_AI_KEY_FILE!, "utf8").trim();
const c = new Client("https://gateway.example:8080", key, { caFile: "/etc/p2p/gateway-ca.pem" });

const r = await c.chat({ model: "qwen2.5:7b", messages: [{ role: "user", content: "Say hello" }] });
console.log(r.choices[0].message.content);

for await (const ch of c.chatStream({ model: "qwen2.5:7b", messages: [{ role: "user", content: "Count to 5" }] })) {
  process.stdout.write(ch.choices[0]?.delta.content ?? "");
}

try {
  await c.usage();
} catch (e) {
  if (e instanceof APIError && e.status === 429) await new Promise((r) => setTimeout(r, e.retryAfter * 1000));
}
c.close(); // lets a short script exit at once (keep-alive sockets)
```

Files, projects, runs, and a route without a typed method:

```ts
import { createReadStream, createWriteStream } from "node:fs";
const f = await c.uploadFile("report.pdf", createReadStream("report.pdf"));
await c.downloadFile(f.id, createWriteStream("copy.pdf", { flags: "wx", mode: 0o600 })); // wx: never overwrite
const p = await c.createProject("demo");
const ev = await c.run({ steps: [{ argv: ["python3", "-c", "print(1)"] }], wall_s: 60 });
const ws = await c.raw("GET", `/v1/projects/${p.id}/workspace`);
```

Abort a call or a stream:

```ts
const ac = new AbortController();
setTimeout(() => ac.abort(), 10_000);
await c.chat(req, { signal: ac.signal });
```

## 5. Dependencies
| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Node.js | 20 or newer (CI uses 22) | runtime: node:https, node:crypto, node:stream | Use a supported release line with current patches. |
| typescript | 5.9.3 (dev only, exact) | compiler | `npm audit` on 2026-11-12: 0 vulnerabilities. |
| @types/node | 22.20.5 (dev only, exact) | type definitions | same audit, 0 vulnerabilities. |

No runtime dependencies: the published package would need nothing from npm.

## 6. Limitations and known risks
* Node.js only (node:https). Not for browsers: a browser must not hold a gateway key.
* `HTTPS_PROXY` is not used (node:https has no proxy support); use a direct route or a forward proxy outside the
  client.
* Resumable uploads, artifacts, exports, workspaces, agent runs and the Ollama routes go through `raw` for now.
* No automatic retries; the caller decides (`APIError.retryAfter`).
* `downloadFile` writes before it can check the digest; on a mismatch it throws and the caller must discard what was
  written (open the target with `flags: "wx"` and delete it on error).
* `allowInsecureHttp` sends the key in clear text off loopback. **INSECURE — DEV ONLY.**
* Not published to npm yet. Writing code with these controls does not by itself make a system compliant with any
  standard.

## 7. Troubleshooting
| Error | Fix |
|---|---|
| `plain http is allowed only to a loopback gateway; use https` | Use the gateway's https URL. |
| `unable to verify the first certificate` / `self-signed certificate` | Pass the gateway's CA as `caFile`. |
| `the CA file holds no PEM certificate` | Convert the CA to PEM (`openssl x509 -inform der -in ca.der -out ca.pem`). |
| `gateway answered 302 ... redirect refused` | Use the final URL a proxy redirects to. |
| `the call timed out` | Raise `timeoutMs` (or pass it per call); a busy network can take minutes for a whole answer. |
| `the stream ended before [DONE]` | The connection dropped; the answer may be cut. Retry. |
| `p2pai: invalid id` | The id holds characters ids never have; nothing was sent. |
| The script does not exit | Call `client.close()` to drop keep-alive sockets. |
