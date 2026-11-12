# Python client library (`p2pai`)

## 1. Overview
`P2P-AI-Clients/Python` is the Python client of the gateway API, the third client SDK after Go
([client-sdk-go.md](client-sdk-go.md)) and TypeScript ([client-sdk-typescript.md](client-sdk-typescript.md)). It has
the same coverage and the same security rules, and uses only the Python standard library (3.9+).

| Area | Methods | Gateway routes |
|---|---|---|
| Health and models | `health`, `models`, `model` | `GET /health`, `GET /v1/models`, `GET /v1/models/{id}` |
| Chat | `chat`, `chat_stream` (an iterator of chunks) | `POST /v1/chat/completions` (JSON or SSE) |
| Embeddings | `embeddings` | `POST /v1/embeddings` |
| Usage and jobs | `usage`, `job` | `GET /v1/usage`, `GET /v1/jobs/{id}` |
| Files | `upload_file` (bytes or a binary file, streamed), `files`, `file`, `download_file` (to a binary file), `delete_file` | `/v1/files...` |
| Projects | `create_project`, `projects`, `project`, `delete_project` | `/v1/projects`, `/v1/projects/{id}` |
| Sandbox runs | `run` | `POST /v1/runs` ([sandbox-runner.md](sandbox-runner.md)) |
| Anything else | `raw` | any clean `/v1/...` path |

Answers are the gateway's JSON as dicts (OpenAI shapes for chat and embeddings), so code written for the OpenAI
answer format reads them unchanged.

## 2. How it works
```mermaid
flowchart LR
  app[Python program] -->|Client: URL, key, options| c[Client]
  c -->|checks: https or loopback, key format, id allow-list| c
  c -->|http.client + ssl, TLS 1.2+, verified, Bearer key, no redirects| gw[Gateway]
  gw -->|JSON, or SSE| c
  c -->|bounded read, dict or APIError| app
```

* `Client(...)` checks the URL, key and options and builds one `ssl.create_default_context()` (verification and
  hostname checks on), with `minimum_version = TLSv1_2` and the CA file if given. No connection is made yet.
* Each call opens its own `http.client.HTTPSConnection` with that context and closes it afterwards, so a `Client` can
  be shared between threads. `http.client` never follows redirects; a 3xx is an `APIError` ("redirect refused").
  (`urllib.request` was not used because it follows redirects by default.)
* `timeout` (default 300 s) applies to the connect and to each socket read, also inside streams.
* JSON answers are read up to `max_response_bytes` (16 MiB), error bodies up to 64 KiB, SSE lines up to 1 MiB, and
  downloads up to `max_download_bytes` (1 GiB) with the length and SHA-256 ETag checked.
* `chat` and `chat_stream` merge `extra` first and the typed fields after, so `extra` cannot change the model,
  messages or `stream`.
* `upload_file` builds the multipart body with a random boundary (`secrets.token_hex`) and streams a file object in
  64 KiB chunks (chunked transfer encoding).

## 3. How it is secure
The threat model is the Go library's ([client-sdk-go.md](client-sdk-go.md#3-how-it-is-secure)).

| Threat | Control | Standard |
|---|---|---|
| Key and prompts read on the network | https required; plain http only to loopback, or with `allow_insecure_http` (DEV ONLY) | CWE-319, NIST SC-8 |
| A forged certificate | `ssl.create_default_context` (CERT_REQUIRED, check_hostname); no option turns it off | CWE-295, NIST SC-13 |
| Old TLS | `minimum_version = TLSv1_2`; a test refuses a TLS 1.1 server (and fails when the minimum is lowered) | NIST SP 800-52r2 |
| The key sent elsewhere by a redirect | `http.client` does not follow redirects; a 3xx is an error | CWE-601 |
| Header injection | key: printable ASCII without spaces, at most 512 bytes; user agent without control characters | CWE-113 |
| Path injection | ids allow-listed; model names allow-listed; `raw` takes clean `/v1` paths only; nothing is sent for a bad id | CWE-22, CWE-74 |
| Multipart field injection | file name is the base name without `"` or control characters; random boundary | CWE-93, CWE-73 |
| Memory exhaustion | every answer, error body, SSE line and download capped | CWE-400, CWE-770 |
| A cut or altered download | length and SHA-256 ETag checked | CWE-345 |
| Unsafe parsing | `json.loads` only; no pickle, eval or YAML | CWE-502 |
| Log or terminal forgery | control characters removed from the gateway's message, code, type and request id | CWE-117, CWE-150 |
| The key in logs | a name-mangled attribute; `repr`/`str` print the URL only; no error holds it | CWE-532, CWE-209 |
| `extra` changing typed fields | typed fields win | CWE-915 |

Mutation checks (2026-11-12): lowering the TLS minimum, an unverified context, http off loopback, no response cap, no
digest check, `extra` winning over typed fields, no id check, no SSE line cap and 3xx accepted as success each fail a
unit test.

## 4. How to use it
From the checkout (the package is not on PyPI yet):

```sh
cd P2P-AI-Clients/Python
python3 -m unittest discover -s tests      # or python3 -m pytest -q
python3 -m pip install .                   # installs the package "p2pai" (no dependencies)
```

```python
from pathlib import Path
from p2pai import APIError, Client

# SECURITY: the key comes from a 0600 file or a secrets manager, never from source code (CWE-798).
key = Path("~/.p2pai.key").expanduser().read_text().strip()
c = Client("https://gateway.example:8080", key, ca_file="/etc/p2p/gateway-ca.pem")

r = c.chat("qwen2.5:7b", [{"role": "user", "content": "Say hello"}])
print(r["choices"][0]["message"]["content"])

for chunk in c.chat_stream("qwen2.5:7b", [{"role": "user", "content": "Count to 5"}]):
    print(chunk["choices"][0]["delta"].get("content", ""), end="", flush=True)

try:
    c.usage()
except APIError as e:
    if e.status == 429:
        print("retry after", e.retry_after, "s")
```

Files, projects, runs, and a route without a typed method:

```python
with open("report.pdf", "rb") as f:
    rec = c.upload_file("report.pdf", f)
with open("copy.pdf", "xb") as out:          # "x": never overwrite an existing file
    c.download_file(rec["id"], out)
p = c.create_project("demo")
ev = c.run([{"argv": ["python3", "-c", "print(1)"]}], wall_s=60)
ws = c.raw("GET", f"/v1/projects/{p['id']}/workspace")
```

A higher trust level and an application user agent:

```python
c = Client(url, key, trust="private", user_agent="myapp/1.2", timeout=120)
```

## 5. Dependencies
| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Python | 3.9 or newer (CI uses 3.12; tested on 3.13) | runtime: http.client, ssl, json, hashlib, secrets | Use a supported Python with current patches; `ssl` uses the system OpenSSL. |
| setuptools | 69 or newer, build only | `pip install .` | Not needed to use the package from the checkout. |

No runtime dependencies, so `pip-audit` has nothing to check for this package.

## 6. Limitations and known risks
* Proxies (`HTTPS_PROXY`) are not used; `http.client` has no proxy support of its own.
* One connection per call (no keep-alive pool): simple and thread-safe, slower for many small calls.
* Resumable uploads, artifacts, exports, workspaces, agent runs and the Ollama routes go through `raw` for now.
* No automatic retries; the caller decides (`APIError.retry_after`).
* `download_file` writes before it can check the digest; on a mismatch it raises and the caller must discard what was
  written (open with `"xb"` and delete on error).
* `allow_insecure_http` sends the key in clear text off loopback. **INSECURE — DEV ONLY.**
* No async API yet. Writing code with these controls does not by itself make a system compliant with any standard.

## 7. Troubleshooting
| Error | Fix |
|---|---|
| `plain http is allowed only to a loopback gateway; use https` | Use the gateway's https URL. |
| `[SSL: CERTIFICATE_VERIFY_FAILED]` | Pass the gateway's CA as `ca_file`. |
| `the CA file cannot be read or holds no PEM certificate` | Check the path; convert a DER CA to PEM. |
| `gateway answered 302 ... redirect refused` | Use the final URL a proxy redirects to. |
| `TimeoutError` / `timed out` inside `ConnectionError` | Raise `timeout`; a whole answer on a busy network can take minutes. |
| `the stream ended before [DONE]` | The connection dropped; the answer may be cut. Retry. |
| `p2pai: invalid id` (`InvalidIdError`) | The id holds characters ids never have; nothing was sent. |
