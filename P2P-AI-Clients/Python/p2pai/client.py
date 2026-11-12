"""The Python client of a P2P AI gateway (docs/features/client-sdk-python.md).

Purpose: the same client as the Go and TypeScript libraries (P2P-AI-Clients/Go, P2P-AI-Clients/TypeScript) for Python
programs: models, chat (whole, or streamed as an iterator), embeddings, usage, job progress, files, projects and sandbox
runs, plus ``raw`` for other ``/v1`` routes.

Inputs / trust boundaries: the gateway URL, API key and request values come from the calling program; every response
is untrusted network data. The client checks what it sends and bounds what it reads.

Security controls:
  - CWE-319, NIST SC-8: https is required, except for a loopback gateway; plain http elsewhere needs
    ``allow_insecure_http`` (INSECURE - DEV ONLY).
  - CWE-295, NIST SP 800-52r2: ``ssl.create_default_context`` (hostname check and verification on, never turned off),
    ``minimum_version = TLSv1_2``; an optional CA file replaces the default roots.
  - CWE-601: ``http.client`` never follows redirects; a 3xx is an APIError, so the key never reaches another URL.
  - CWE-113: the key and user agent are checked for control characters before use.
  - CWE-22, CWE-74: ids are allow-listed before they go into a path; ``raw`` takes clean ``/v1`` paths only.
  - CWE-400: JSON answers, error bodies, SSE lines and downloads are capped; a larger answer is an error, not a cut.
  - CWE-345: a download is checked against the gateway's SHA-256 ETag.
  - CWE-532, CWE-209: no error and no ``repr`` holds the key.
  - CWE-117, CWE-150: control characters are removed from the gateway's error texts.
  - CWE-502: answers are parsed with ``json.loads`` only (no pickle, no eval).

Dependencies: Python 3.9+ standard library only (http.client, ssl, json, hashlib, secrets).
"""
from __future__ import annotations

import hashlib
import http.client
import ipaddress
import json
import posixpath
import re
import secrets
import ssl
import urllib.parse
from typing import IO, Any, BinaryIO, Dict, Iterator, List, Mapping, Optional, Union

VERSION = "0.1.0"

DEFAULT_MAX_RESPONSE = 16 << 20  # the gateway's own request cap
DEFAULT_MAX_DOWNLOAD = 1 << 30
DEFAULT_TIMEOUT = 300.0
MAX_ERROR_BODY = 64 << 10
MAX_SSE_LINE = 1 << 20

_ID_RE = re.compile(r"[A-Za-z0-9_-]{1,128}")
_MODEL_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}")
_CTL_RE = re.compile(r"[\x00-\x1f\x7f-\x9f]")
_KEY_RE = re.compile(r"[\x21-\x7e]{1,512}")


def clean(s: str, n: int) -> str:
    """Remove control characters and cut to n characters (CWE-117, CWE-150)."""
    return _CTL_RE.sub("", str(s))[:n]


class APIError(Exception):
    """A non-2xx answer from the gateway, in its error format {"error":{"message","type","code"}}.

    Attributes: status, detail (the gateway's message), code, type, request_id, retry_after (seconds, 0 when absent).
    """

    def __init__(self, status: int, detail: str = "", code: str = "", type_: str = "", request_id: str = "",
                 retry_after: int = 0) -> None:
        text = f"gateway answered {status}"
        if code:
            text += f" ({code})"
        if detail:
            text += f": {detail}"
        if request_id:
            text += f" [request {request_id}]"
        super().__init__(text)
        self.status, self.detail, self.code, self.type = status, detail, code, type_
        self.request_id, self.retry_after = request_id, retry_after


class InvalidIdError(ValueError):
    """Raised before any request when an id has characters an id never has."""

    def __init__(self) -> None:
        super().__init__("p2pai: invalid id")


def _check_id(i: str) -> str:
    if not isinstance(i, str) or not _ID_RE.fullmatch(i):
        raise InvalidIdError()
    return i


def _is_loopback(host: str) -> bool:
    h = host.strip("[]").lower()
    if h == "localhost":
        return True
    try:
        return ipaddress.ip_address(h).is_loopback
    except ValueError:
        return False


class _Response:
    """An open 2xx response with its connection; close() releases both."""

    def __init__(self, conn: http.client.HTTPConnection, res: http.client.HTTPResponse) -> None:
        self.conn, self.res = conn, res

    @property
    def status(self) -> int:
        return self.res.status

    def header(self, name: str) -> str:
        return self.res.getheader(name) or ""

    def close(self) -> None:
        try:
            self.res.close()
        finally:
            self.conn.close()


class Client:
    """The client of one gateway with one API key. One connection per call, so it is safe to share between threads."""

    def __init__(self, base_url: str, key: str, *, ca_file: Optional[str] = None, timeout: float = DEFAULT_TIMEOUT,
                 max_response_bytes: int = DEFAULT_MAX_RESPONSE, max_download_bytes: int = DEFAULT_MAX_DOWNLOAD,
                 trust: str = "", allow_insecure_http: bool = False, user_agent: str = "") -> None:
        """Check every setting and prepare the TLS context. No connection is made here.

        :param base_url: the gateway, for example "https://gw.example:8080" (a path prefix is kept).
        :param key: the API key (from a file or a secrets manager; never hard-code it, CWE-798).
        :param ca_file: PEM file of the CA that signs the gateway's certificate; replaces the default roots.
        :param timeout: seconds for connect and each read of calls that are not streams (streams: the same per read).
        :param trust: "", "public", "trusted" or "private" (header X-P2P-Trust; it can only raise the key's level).
        :param allow_insecure_http: SECURITY-WARNING: INSECURE - DEV ONLY; plain http to a non-loopback gateway.
        :raises ValueError: a bad URL, key, trust level, user agent or CA file. The message never echoes the key.
        """
        u = urllib.parse.urlsplit(str(base_url).strip())
        if u.scheme not in ("http", "https") or not u.hostname:
            raise ValueError("p2pai: the gateway URL must be an absolute http(s) URL")
        # SECURITY: no credentials in the URL (CWE-598), no query or fragment glued onto every path.
        if u.username or u.password or u.query or u.fragment or "@" in u.netloc:
            raise ValueError("p2pai: the gateway URL must not hold user info, a query or a fragment")
        try:
            port = u.port
        except ValueError:
            raise ValueError("p2pai: the gateway URL has an invalid port") from None
        # SECURITY: plain http only to loopback unless the caller opts in (CWE-319).
        if u.scheme == "http" and not _is_loopback(u.hostname) and not allow_insecure_http:
            raise ValueError("p2pai: plain http is allowed only to a loopback gateway; use https")
        # SECURITY: the key goes into a header; refuse what could split it (CWE-113).
        if not isinstance(key, str) or not key:
            raise ValueError("p2pai: an API key is required")
        if not _KEY_RE.fullmatch(key):
            raise ValueError("p2pai: the API key has an invalid format")
        if trust not in ("", "public", "trusted", "private"):
            raise ValueError('p2pai: trust must be "public", "trusted" or "private"')
        ua = f"p2pai-py/{VERSION}"
        if user_agent.strip():
            if len(user_agent) > 200 or _CTL_RE.search(user_agent):
                raise ValueError("p2pai: invalid user_agent")
            ua = f"{user_agent.strip()} {ua}"
        self._scheme, self._host, self._port = u.scheme, u.hostname, port
        self._base_path = u.path.rstrip("/")
        self.__key = key  # SECURITY: name-mangled, never in repr or errors (CWE-532)
        self._timeout = timeout if timeout and timeout > 0 else DEFAULT_TIMEOUT
        self._max_resp = max_response_bytes if max_response_bytes > 0 else DEFAULT_MAX_RESPONSE
        self._max_download = max_download_bytes if max_download_bytes > 0 else DEFAULT_MAX_DOWNLOAD
        self._trust, self._ua = trust, ua
        self._ctx: Optional[ssl.SSLContext] = None
        if u.scheme == "https":
            try:
                # SECURITY: verification and hostname checks on (CWE-295); TLS 1.2 minimum (NIST SP 800-52r2).
                ctx = ssl.create_default_context(cafile=ca_file) if ca_file else ssl.create_default_context()
            except (OSError, ssl.SSLError):
                raise ValueError("p2pai: the CA file cannot be read or holds no PEM certificate") from None
            ctx.minimum_version = ssl.TLSVersion.TLSv1_2
            self._ctx = ctx
        elif ca_file:
            raise ValueError("p2pai: a CA file needs an https URL")

    @property
    def base_url(self) -> str:
        """The gateway URL (never the key)."""
        host = f"[{self._host}]" if ":" in self._host else self._host
        port = f":{self._port}" if self._port else ""
        return f"{self._scheme}://{host}{port}{self._base_path}"

    def __repr__(self) -> str:
        return f"p2pai.Client({self.base_url})"

    __str__ = __repr__

    # ------------------------------------------------------------------ transport

    def _connect(self, timeout: Optional[float]) -> http.client.HTTPConnection:
        if self._ctx is not None:
            return http.client.HTTPSConnection(self._host, self._port, timeout=timeout, context=self._ctx)
        return http.client.HTTPConnection(self._host, self._port, timeout=timeout)

    def _send(self, method: str, path: str, *, query: Optional[Mapping[str, str]] = None,
              body: Union[bytes, Iterator[bytes], None] = None, content_type: str = "",
              accept: str = "application/json", timeout: Optional[float] = None) -> _Response:
        """Send one request; return the open response when its status is 2xx, else raise APIError."""
        target = urllib.parse.quote(self._base_path + path, safe="/:@-._~!$&'()*+,;=")
        if query:
            target += "?" + urllib.parse.urlencode(dict(query))
        headers = {
            # SECURITY: the key goes only into this header, to the host fixed in __init__ (CWE-522).
            "Authorization": "Bearer " + self.__key,
            "User-Agent": self._ua,
            "Accept": accept,
        }
        if content_type:
            headers["Content-Type"] = content_type
        if self._trust:
            headers["X-P2P-Trust"] = self._trust
        conn = self._connect(self._timeout if timeout is None else timeout)
        try:
            if body is None or isinstance(body, bytes):
                conn.request(method, target, body=body, headers=headers)
            else:
                conn.request(method, target, body=body, headers=headers, encode_chunked=True)
            res = conn.getresponse()
        except (OSError, http.client.HTTPException) as e:
            conn.close()
            # SECURITY: the message holds the path and the error class/text, never the headers (CWE-209).
            raise ConnectionError(f"p2pai: {method} {self._base_path + path}: {clean(str(e) or type(e).__name__, 300)}") from e
        if 200 <= res.status < 300:
            return _Response(conn, res)
        try:
            raw = res.read(MAX_ERROR_BODY)
        except (OSError, http.client.HTTPException):
            raw = b""
        finally:
            conn.close()
        raise _api_error(res.status, res, raw)

    def _read_capped(self, r: _Response, cap: int) -> bytes:
        # SECURITY: read at most cap+1 bytes; a larger answer is refused, not cut (CWE-400).
        data = r.res.read(cap + 1)
        if len(data) > cap:
            raise ValueError("p2pai: the response is larger than max_response_bytes")
        return data

    def _json(self, method: str, path: str, body: Any = None, query: Optional[Mapping[str, str]] = None,
              timeout: Optional[float] = None) -> Any:
        payload = None if body is None else json.dumps(body).encode("utf-8")
        r = self._send(method, path, query=query, body=payload, content_type="application/json" if payload else "",
                       timeout=timeout)
        try:
            raw = self._read_capped(r, self._max_resp)
        finally:
            r.close()
        if r.status == 204 or not raw.strip():
            return None
        try:
            return json.loads(raw)  # SECURITY: data only, never eval or pickle (CWE-502)
        except ValueError:
            raise ValueError("p2pai: the gateway's answer is not valid JSON") from None

    # ------------------------------------------------------------------ inference

    def health(self) -> Dict[str, Any]:
        """GET /health: {"status", "nodes_online"}."""
        return self._json("GET", "/health")

    def models(self) -> List[Dict[str, Any]]:
        """The models some node can serve now, filtered by the key's allow-list."""
        return (self._json("GET", "/v1/models") or {}).get("data") or []

    def model(self, model_id: str) -> Dict[str, Any]:
        """One catalog entry (APIError 404 when nobody serves it)."""
        # SECURITY: allow-list before the name goes into the path (CWE-22).
        if not isinstance(model_id, str) or not _MODEL_RE.fullmatch(model_id) or ".." in model_id:
            raise InvalidIdError()
        return self._json("GET", "/v1/models/" + model_id)

    @staticmethod
    def _chat_body(model: str, messages: List[Dict[str, Any]], stream: bool, extra: Optional[Mapping[str, Any]],
                   fields: Mapping[str, Any]) -> Dict[str, Any]:
        # SECURITY: extra first, typed fields after, so extra cannot change model, messages or stream (CWE-915).
        body: Dict[str, Any] = dict(extra or {})
        body.update({k: v for k, v in fields.items() if v is not None})
        body.update({"model": model, "messages": messages, "stream": stream})
        return body

    def chat(self, model: str, messages: List[Dict[str, Any]], *, temperature: Optional[float] = None,
             max_tokens: Optional[int] = None, tools: Optional[list] = None, requirements: Optional[dict] = None,
             extra: Optional[Mapping[str, Any]] = None) -> Dict[str, Any]:
        """A chat completion, waiting for the whole answer (the OpenAI response object)."""
        body = self._chat_body(model, messages, False, extra, {"temperature": temperature, "max_tokens": max_tokens,
                                                                 "tools": tools, "requirements": requirements})
        return self._json("POST", "/v1/chat/completions", body)

    def chat_stream(self, model: str, messages: List[Dict[str, Any]], *, temperature: Optional[float] = None,
                    max_tokens: Optional[int] = None, extra: Optional[Mapping[str, Any]] = None) -> Iterator[Dict[str, Any]]:
        """A streamed chat completion: ``for chunk in client.chat_stream(...)``.

        Ends at [DONE]; raises APIError on an error event and ConnectionError when the connection ends without [DONE].
        Leaving the loop early closes the connection (the generator's finally).
        SECURITY: ":" comment lines and other SSE fields are skipped; each line is at most 1 MiB (CWE-400).
        """
        body = self._chat_body(model, messages, True, extra, {"temperature": temperature, "max_tokens": max_tokens})
        r = self._send("POST", "/v1/chat/completions", body=json.dumps(body).encode("utf-8"),
                       content_type="application/json", accept="text/event-stream")
        try:
            if not r.header("Content-Type").startswith("text/event-stream"):
                raise ValueError("p2pai: the gateway did not answer with an event stream")
            req_id = clean(r.header("X-Request-Id"), 64)
            while True:
                line = r.res.readline(MAX_SSE_LINE + 1)
                if not line:
                    raise ConnectionError("p2pai: the stream ended before [DONE]; the answer may be cut")
                if len(line) > MAX_SSE_LINE:
                    raise ValueError("p2pai: a stream line is longer than 1 MiB")
                text = line.decode("utf-8", "replace").rstrip("\r\n")
                if not text.startswith("data:"):
                    continue  # blank separators, ": p2p" comments, event:/id: fields
                data = text[5:].strip()
                if data == "[DONE]":
                    return
                try:
                    obj = json.loads(data)
                except ValueError:
                    raise ValueError("p2pai: the stream holds an event that is not valid JSON") from None
                err = obj.get("error") if isinstance(obj, dict) else None
                if err is not None:
                    e = err if isinstance(err, dict) else {"message": str(err)}
                    raise APIError(r.status, clean(str(e.get("message", "")), 500),
                                   clean(e["code"], 64) if isinstance(e.get("code"), str) else "",
                                   clean(e["type"], 64) if isinstance(e.get("type"), str) else "", req_id)
                yield obj
        finally:
            r.close()

    def embeddings(self, model: str, input: Union[str, List[str]], dimensions: Optional[int] = None) -> Dict[str, Any]:
        """One vector per input (POST /v1/embeddings)."""
        body: Dict[str, Any] = {"model": model, "input": input}
        if dimensions:
            body["dimensions"] = dimensions
        return self._json("POST", "/v1/embeddings", body)

    def usage(self) -> Dict[str, Any]:
        """The key's own usage, cap and what is left this month."""
        return self._json("GET", "/v1/usage")

    def job(self, job_id: str) -> Dict[str, Any]:
        """A job's progress (state, stage, progress, ETA)."""
        return self._json("GET", "/v1/jobs/" + _check_id(job_id))

    # ------------------------------------------------------------------ files

    def upload_file(self, filename: str, content: Union[bytes, BinaryIO], purpose: str = "") -> Dict[str, Any]:
        """Upload one small file (POST /v1/files, multipart). ``content`` is bytes or a binary file object (streamed).

        SECURITY: the base name only is sent, without quotes or control characters (CWE-73, CWE-93); the boundary is
        random (secrets), so file content cannot forge it.
        """
        name = posixpath.basename(str(filename).replace("\\", "/"))
        if not name or name in (".", "..") or len(name) > 255 or _CTL_RE.search(name) or '"' in name:
            raise ValueError("p2pai: invalid file name")
        if len(purpose) > 64 or _CTL_RE.search(purpose) or '"' in purpose:
            raise ValueError("p2pai: invalid purpose")
        boundary = "p2pai-" + secrets.token_hex(16)
        head = b""
        if purpose:
            head += (f'--{boundary}\r\nContent-Disposition: form-data; name="purpose"\r\n\r\n{purpose}\r\n').encode()
        head += (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{name}"\r\n'
                 "Content-Type: application/octet-stream\r\n\r\n").encode("utf-8")
        tail = f"\r\n--{boundary}--\r\n".encode()
        ctype = f"multipart/form-data; boundary={boundary}"
        if isinstance(content, (bytes, bytearray)):
            r = self._send("POST", "/v1/files", body=head + bytes(content) + tail, content_type=ctype)
        else:
            def chunks() -> Iterator[bytes]:
                yield head
                while True:
                    b = content.read(64 << 10)
                    if not b:
                        break
                    yield b
                yield tail
            r = self._send("POST", "/v1/files", body=chunks(), content_type=ctype)
        try:
            return json.loads(self._read_capped(r, self._max_resp))
        except ValueError as e:
            raise ValueError("p2pai: the gateway's answer is not valid JSON") from e
        finally:
            r.close()

    def files(self) -> List[Dict[str, Any]]:
        """The key's own files."""
        return (self._json("GET", "/v1/files") or {}).get("data") or []

    def file(self, file_id: str) -> Dict[str, Any]:
        """One file's record."""
        return self._json("GET", "/v1/files/" + _check_id(file_id))

    def delete_file(self, file_id: str) -> None:
        """Delete one of the key's files."""
        self._json("DELETE", "/v1/files/" + _check_id(file_id))

    def download_file(self, file_id: str, dest: IO[bytes]) -> int:
        """Write a file's content to ``dest`` and return the number of bytes.

        SECURITY: capped at max_download_bytes (CWE-400); length and SHA-256 ETag checked (CWE-345). On a mismatch the
        bytes are already in ``dest``: the caller must discard them (open the target with mode "xb").
        """
        _check_id(file_id)
        r = self._send("GET", f"/v1/files/{file_id}/content", accept="*/*")
        try:
            declared = int(r.header("Content-Length") or -1)
            if declared > self._max_download:
                raise ValueError("p2pai: the download is larger than max_download_bytes")
            h = hashlib.sha256()
            n = 0
            while True:
                b = r.res.read(64 << 10)
                if not b:
                    break
                n += len(b)
                if n > self._max_download:
                    raise ValueError("p2pai: the download is larger than max_download_bytes")
                h.update(b)
                dest.write(b)
            if declared >= 0 and n != declared:
                raise ConnectionError("p2pai: the download was cut")
            etag = r.header("ETag").removeprefix("W/").strip('"')
            if re.fullmatch(r"[0-9a-fA-F]{64}", etag) and etag.lower() != h.hexdigest():
                raise ValueError("p2pai: the downloaded content does not match its SHA-256")
            return n
        finally:
            r.close()

    # ------------------------------------------------------------------ projects and runs

    def create_project(self, name: str, description: str = "") -> Dict[str, Any]:
        """Create a project; the key becomes its owner."""
        if not isinstance(name, str) or not name.strip():
            raise ValueError("p2pai: a project name is required")
        return self._json("POST", "/v1/projects", {"name": name, **({"description": description} if description else {})})

    def projects(self) -> List[Dict[str, Any]]:
        """The projects the key can access."""
        return (self._json("GET", "/v1/projects") or {}).get("data") or []

    def project(self, project_id: str) -> Dict[str, Any]:
        """One project (the key must be a viewer)."""
        return self._json("GET", "/v1/projects/" + _check_id(project_id))

    def delete_project(self, project_id: str) -> None:
        """Delete a project (the key must be the owner)."""
        self._json("DELETE", "/v1/projects/" + _check_id(project_id))

    def run(self, steps: List[Dict[str, Any]], *, files: Optional[Dict[str, str]] = None, wall_s: int = 0,
            **fields: Any) -> Dict[str, Any]:
        """Run steps in one peer's sandbox and wait for the evidence (POST /v1/runs; the gateway needs EXEC).

        Each read waits up to the client timeout plus wall_s.
        """
        if not steps:
            raise ValueError("p2pai: a run needs at least one step")
        body: Dict[str, Any] = {k: v for k, v in fields.items() if v is not None}
        body["steps"] = steps
        if files:
            body["files"] = files
        if wall_s:
            body["wall_s"] = wall_s
        return self._json("POST", "/v1/runs", body, timeout=self._timeout + max(0, wall_s))

    def raw(self, method: str, path: str, body: Any = None, query: Optional[Mapping[str, str]] = None) -> Any:
        """Any JSON call to a "/v1/..." path the client does not wrap yet.

        SECURITY: only a clean /v1 path (no "..", "//", query, fragment, percent, backslash or control characters).
        """
        if method not in ("GET", "POST", "PUT", "PATCH", "DELETE"):
            raise ValueError("p2pai: unsupported method")
        if (not isinstance(path, str) or not path.startswith("/v1/") or posixpath.normpath(path) != path
                or re.search(r"[?#%\\\x00-\x1f\x7f]", path)):
            raise ValueError('p2pai: the path must be a clean "/v1/..." path')
        return self._json(method, path, body, query)


def _api_error(status: int, res: http.client.HTTPResponse, raw: bytes) -> APIError:
    detail = code = typ = ""
    try:
        env = json.loads(raw)
        err = env.get("error") if isinstance(env, dict) else None
        if isinstance(err, str):
            detail = err  # the older {"error": "text"} form
        elif isinstance(err, dict):
            detail = err.get("message") if isinstance(err.get("message"), str) else ""
            code = err.get("code") if isinstance(err.get("code"), str) else ""
            typ = err.get("type") if isinstance(err.get("type"), str) else ""
    except ValueError:
        pass  # not JSON (a proxy's HTML page): status only
    if 300 <= status < 400 and not detail:
        detail = "redirect refused"
    try:
        ra = int(res.getheader("Retry-After") or 0)
    except ValueError:
        ra = 0
    return APIError(status, clean(detail, 500), clean(code, 64), clean(typ, 64), clean(res.getheader("X-Request-Id") or "", 64),
                    ra if 0 < ra < 86400 else 0)

