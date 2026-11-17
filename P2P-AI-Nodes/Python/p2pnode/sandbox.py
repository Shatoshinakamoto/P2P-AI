"""Forward gateway-signed ``run_job`` and ``cancel_run`` commands to a p2psandbox runner (NODE-SPEC section 3.2).

Purpose: the Python counterpart of the Go node's ``sandbox_client.go`` (docs/features/sandbox-runner.md). The node
never runs job code itself. With ``sandbox_socket`` set it passes the gateway's signed envelope, unchanged, over a Unix
socket to the runner container, which verifies the signature again and runs the steps; the node relays the evidence to
the gateway as the command result. Without ``sandbox_socket`` every ``run_job`` is refused.

Process sessions (``sessions_v1``, listed in ``node_features``; added 2026-11-17, as in the Go node's
``sandbox_session.go``, docs/features/sandbox-sessions.md): ``session_open`` and ``session_op`` envelopes are forwarded
unchanged to ``/v1/sandbox/session/open`` and ``/v1/sandbox/session/op``; a ``session_open`` gets ``input_data``
exactly as a run_job. The runner holds the session and checks the signed session id; the node never picks which
session an operation reaches. ``close`` and ``stop`` are accepted in every mode so a node set to DISABLED can still end
work; every other operation follows the mode and origin rule.

Inputs and outputs: the envelope (verified by ``crypto.EnvelopeVerifier`` before it gets here) goes out; the runner's
JSON answer comes back and is treated as untrusted data: size-bounded here and re-validated by the gateway.

Trust boundaries: gateway -> node (signed envelope), node -> runner (a local Unix socket shared with a separate,
locked-down container). This module opens no network connection.

Security controls: opt-in only (NIST CM-7, deny by default); the node's mode and origin policy apply as for
``run_inference``; one forwarded job at a time (CWE-770); bounded answers (CWE-770); fixed error codes, never the
runner's raw output, in failures (CWE-209).

Inputs by reference (``inputs_v1``, listed in ``node_features``; added 2026-11-12, as in the Go node): a run_job may list
inputs ``{path, sha256, bytes, file_id}`` with a grant token (``input_grant``) instead of carrying the files inline.
The node downloads each one from the gateway's ``GET /v1/node/files/{file_id}`` with its session token and the grant,
checks the exact size and SHA-256 against the signed list, and sends the content to the runner as ``input_data`` next
to the unchanged envelope; the runner checks the list again. The grant lets only this peer read only these records,
and the gateway revokes it when the run ends. Workspace snapshots (``workspace_v1``, added 2026-11-17 with
workspace.py): with ``workspace_root`` set, a run_job or session_open that names a project copy this node holds gets
its files as ``workspace_files`` next to the unchanged envelope (NODE-SPEC 3.2); without it such a job is refused.

Security of the downloads: count, total size, digest, file id and grant shape are checked before any download
(CWE-20, CWE-770); each read stops at the signed size plus one byte (CWE-400); the content must match the signed
SHA-256 (CWE-345); the files stay in memory only for the job and are never written to disk; failures carry fixed
texts (CWE-209); a 401 makes the node register again.

Dependencies: Python standard library only (``http.client``, ``socket``, ``json``, ``hashlib``, ``base64``, ``re``).
"""
import base64
import hashlib
import http.client
import json
import re
import socket
import time

# The runner's answer: evidence plus a base64 zip (default limits give about 20 MiB; room for raised limits).
MAX_RUN_RESPONSE = 96 << 20
# GET /v1/sandbox/info and POST /v1/sandbox/cancel answers are small.
MAX_SMALL_RESPONSE = 64 << 10
# A cancel only signals the running job; a slow answer means the runner is stuck.
CANCEL_TIMEOUT_S = 10.0
INFO_TIMEOUT_S = 3.0
# Error codes the runner may report that are passed on to the gateway; anything else becomes "internal".
VALID_CODES = frozenset({"invalid_argument", "permission_denied", "unauthenticated", "expired", "replay",
                         "resource_exhausted", "internal", "unavailable", "not_found", "aborted",
                         "failed_precondition"})
# Mode -> origins it serves, as for run_inference (the Go node's policy.go originAllowed). PUBLIC serves anyone.
ORIGIN_ALLOWED = {"PRIVATE": ("owner",), "TRUSTED": ("owner", "trusted"), "ADMIN_ONLY": ("admin",)}
# Listed under sandbox.node_features: this node downloads run_job inputs by reference.
RUN_INPUTS_FEATURE = "inputs_v1"
# Listed under sandbox.node_features: this node forwards session_open and session_op. The gateway opens sessions only
# when the node and the runner (sandbox.features) both list it.
SESSIONS_FEATURE = "sessions_v1"
# A session_op answer: a read returns at most 64 KiB of output, which JSON escaping can grow about six times, plus the
# process list (the Go node's maxSessionAnswer).
MAX_SESSION_ANSWER = 1 << 20
# A read waits at most 5 s, a stop about 4 s, a close a little longer; an open writes the session's files first.
SESSION_OP_TIMEOUT_S = 30.0
SESSION_OPEN_TIMEOUT_S = 120.0
# The runner's highest P2P_SANDBOX_MAX_FILES and P2P_SANDBOX_MAX_FILES_BYTES; the runner applies its own, usually
# lower, limits again (the Go node's maxRunInputs / maxRunInputBytes).
MAX_RUN_INPUTS = 256
MAX_RUN_INPUT_BYTES = 64 << 20
# Download pacing, as in the Go node's workspace sync: at least 64 KiB/s plus 60 s, five attempts on 429/503, a
# server-requested wait of at most 30 s.
MIN_FETCH_RATE = 64 << 10
MAX_FETCH_ATTEMPTS = 5
MAX_RETRY_WAIT_S = 30.0
_HEX64 = re.compile(r"[0-9a-f]{64}")
_HEX32 = re.compile(r"[0-9a-f]{32}")


class SandboxError(Exception):
    """A forwarded call failed. ``code`` is a NODE-SPEC error code and ``message`` a fixed text (CWE-209)."""

    def __init__(self, code, message):
        super().__init__(message)
        self.code, self.message = code, message


class _UnixConnection(http.client.HTTPConnection):
    """An HTTP/1.1 connection over a Unix socket (the runner listens on nothing else)."""

    def __init__(self, path, timeout):
        super().__init__("sandbox", timeout=timeout)
        self._path = path

    def connect(self):
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        s.settimeout(self.timeout)
        try:
            s.connect(self._path)
        except Exception:
            s.close()
            raise
        self.sock = s


class SandboxClient:
    """Calls a p2psandbox runner on the Unix socket ``path`` (config ``sandbox_socket``)."""

    def __init__(self, path):
        self.path = path

    def _call(self, method, route, body, timeout, limit):
        """Send one request and return (status, decoded JSON object).

        Security: at most ``limit`` bytes are read (CWE-770); a larger, non-JSON or non-object answer is an error with
        a fixed message. Raises SandboxError("unavailable") when the runner cannot be reached.
        """
        conn = _UnixConnection(self.path, timeout)
        try:
            data = None if body is None else json.dumps(body).encode()
            headers = {"Content-Type": "application/json"} if data is not None else {}
            conn.request(method, route, body=data, headers=headers)
            res = conn.getresponse()
            raw = res.read(limit + 1)
            status = res.status
        except (OSError, http.client.HTTPException):
            raise SandboxError("unavailable", "sandbox unreachable")
        finally:
            conn.close()
        if len(raw) > limit:
            raise SandboxError("internal", "sandbox answer too large")
        try:
            out = json.loads(raw)
        except ValueError:
            raise SandboxError("internal", "sandbox answer invalid")
        if not isinstance(out, dict):
            raise SandboxError("internal", "sandbox answer invalid")
        return status, out

    def info(self):
        """The runner's GET /v1/sandbox/info, or None when it does not answer (sent as ``sandbox`` in capabilities)."""
        try:
            status, out = self._call("GET", "/v1/sandbox/info", None, INFO_TIMEOUT_S, MAX_SMALL_RESPONSE)
        except SandboxError:
            return None
        return out if status == 200 else None

    def run(self, envelope, timeout, input_data=None, workspace_files=None):
        """Forward a signed run_job envelope; return {"evidence", "artifact_zip_b64"} or raise SandboxError.

        ``input_data`` (list of base64 str, or None) is the content of the job's inputs by reference, in the order of
        the signed list (fetch_run_inputs).
        Security: the envelope is passed unchanged, so the runner verifies the gateway's signature itself and checks
        every input against the signed list (CWE-345). On a refusal only a known code passes through, and the
        runner's message only when it is short (its messages are fixed texts; CWE-209).
        """
        req = {"envelope": envelope}
        if input_data:
            req["input_data"] = input_data
        # A snapshot of a project copy (workspace.py); an empty copy is [], which the runner tells from "no field".
        if workspace_files is not None:
            req["workspace_files"] = workspace_files
        out = self._post("/v1/sandbox/run", req, timeout, MAX_RUN_RESPONSE, "sandbox refused the job")
        return {"evidence": out.get("evidence"), "artifact_zip_b64": out.get("artifact_zip_b64")}

    def _post(self, route, req, timeout, limit, refused):
        """POST ``req`` to ``route``; return the runner's answer object or raise SandboxError.

        Security: on a refusal only a known code passes through, and the runner's message only when it is a short
        string (its messages are fixed texts; CWE-209). ``refused`` is the fixed text used otherwise.
        """
        status, out = self._call("POST", route, req, timeout, limit)
        if out.get("ok") is not True or status != 200:
            code, msg = "internal", refused
            em = out.get("error")
            if isinstance(em, dict):
                if em.get("code") in VALID_CODES:
                    code = em["code"]
                if isinstance(em.get("message"), str) and 0 < len(em["message"]) <= 200:
                    msg = em["message"]
            raise SandboxError(code, msg)
        return out

    def session_open(self, envelope, input_data=None, workspace_files=None):
        """Forward a signed session_open envelope; return ``{"session": ...}`` or raise SandboxError.

        ``input_data`` is the content of the session's inputs by reference, as for ``run``. Security: the envelope is
        passed unchanged; the runner verifies it and owns the session (CWE-345).
        """
        req = {"envelope": envelope}
        if input_data:
            req["input_data"] = input_data
        if workspace_files is not None:
            req["workspace_files"] = workspace_files
        out = self._post("/v1/sandbox/session/open", req, SESSION_OPEN_TIMEOUT_S, MAX_SESSION_ANSWER,
                         "sandbox refused the session")
        return {"session": out.get("session")}

    def session_op(self, envelope):
        """Forward a signed session_op envelope; return the runner's ``result`` object or raise SandboxError.

        Security: the runner checks the signed session id, so the node cannot send an operation to another session
        (CWE-284); the answer is bounded (CWE-770).
        """
        out = self._post("/v1/sandbox/session/op", {"envelope": envelope}, SESSION_OP_TIMEOUT_S,
                         MAX_SESSION_ANSWER, "sandbox refused the command")
        return out.get("result")

    def cancel(self, envelope):
        """Forward a signed cancel_run envelope; return True when the job was running and is being stopped.

        Security: the node does not decide which job stops; the runner checks the signature, replay cache and job id
        (CWE-345, CWE-284). A refusal carries a fixed message, never the runner's text (CWE-209).
        """
        status, out = self._call("POST", "/v1/sandbox/cancel", {"envelope": envelope}, CANCEL_TIMEOUT_S,
                                 MAX_SMALL_RESPONSE)
        if out.get("ok") is not True or status != 200:
            em = out.get("error")
            code = em.get("code") if isinstance(em, dict) and em.get("code") in VALID_CODES else "internal"
            raise SandboxError(code, "sandbox refused the cancel")
        return out.get("cancelled") is True


def run_job_refusal(cfg, body):
    """The node's own checks of a run_job body before it is forwarded; returns None or (code, message).

    Security: deny by default without a socket (NIST CM-7); DISABLED refuses; the same origin rule as run_inference
    (PRIVATE serves owner, TRUSTED owner|trusted, ADMIN_ONLY admin, PUBLIC anyone; NIST AC-3). A workspace snapshot
    is refused unless ``workspace_root`` is set (then the node lists ``workspace_v1`` in ``node_features``, so a
    correct gateway sends one only then). Inputs by reference are checked by parse_run_inputs.
    """
    if not cfg.get("sandbox_socket"):
        return "permission_denied", "sandbox_disabled"
    mode = cfg.get("mode", "PUBLIC")
    if mode == "DISABLED":
        return "permission_denied", "disabled"
    allowed = ORIGIN_ALLOWED.get(mode)
    if allowed is not None and (body.get("origin") or "public") not in allowed:
        return "permission_denied", "origin_denied"
    if body.get("workspace") is not None and not cfg.get("workspace_root"):
        return "failed_precondition", "workspace sync is off on this node"
    return None


def session_refusal(cfg, ctype, body):
    """The node's own checks of a session_open or session_op body; returns None or (code, message).

    Security: deny by default without a socket (NIST CM-7). Ending work (``session_op`` ``close`` and ``stop``) is
    allowed in every mode; anything that starts or feeds work follows DISABLED and the origin rule, as run_job does
    (NIST AC-3). A session_open with a workspace snapshot is refused unless ``workspace_root`` is set.
    """
    if not cfg.get("sandbox_socket"):
        return "permission_denied", "sandbox_disabled"
    ending = ctype == "session_op" and body.get("op") in ("close", "stop")
    if not ending:
        mode = cfg.get("mode", "PUBLIC")
        if mode == "DISABLED":
            return "permission_denied", "disabled"
        allowed = ORIGIN_ALLOWED.get(mode)
        if allowed is not None and (body.get("origin") or "public") not in allowed:
            return "permission_denied", "origin_denied"
    if ctype == "session_open" and body.get("workspace") is not None and not cfg.get("workspace_root"):
        return "failed_precondition", "workspace sync is off on this node"
    return None


def parse_run_inputs(body):
    """Validate the optional ``inputs`` and ``input_grant`` of a run_job body; return ``(inputs, grant)``.

    Args:
        body (dict): the verified run_job body.
    Returns:
        tuple[list[dict], str]: ``[{"sha256", "bytes", "file_id"}, ...]`` in the signed order (empty when the job has
        no inputs) and the grant token.
    Raises:
        SandboxError("invalid_argument", fixed text): a list that is not a list of at most 256 objects, a grant that
        is not 64 lowercase hex characters, a digest that is not 64 hex, a file id that is not 32 hex, a size that is
        not a non-negative whole number, or more than 64 MiB in total.
    Security: everything is checked before any download (CWE-20, CWE-770). The paths are not used on the node: the
    runner validates them against its own rules.
    """
    raw = body.get("inputs")
    if raw is None:
        return [], ""
    if not isinstance(raw, list) or len(raw) > MAX_RUN_INPUTS:
        raise SandboxError("invalid_argument", "inputs must be a list of at most 256")
    if not raw:
        return [], ""
    grant = body.get("input_grant")
    if not isinstance(grant, str) or not _HEX64.fullmatch(grant):
        raise SandboxError("invalid_argument", "input_grant is invalid")
    out, total = [], 0
    for item in raw:
        if not isinstance(item, dict):
            raise SandboxError("invalid_argument", "inputs[] must be objects")
        size = item.get("bytes")
        # SECURITY: bool is an int in Python; a float must be whole (the gateway sends JSON numbers).
        if isinstance(size, bool) or not isinstance(size, (int, float)) or size < 0 or size != int(size):
            raise SandboxError("invalid_argument", "inputs[].bytes is invalid")
        sha, fid = item.get("sha256"), item.get("file_id")
        if not (isinstance(sha, str) and _HEX64.fullmatch(sha) and isinstance(fid, str) and _HEX32.fullmatch(fid)):
            raise SandboxError("invalid_argument", "inputs[] has an invalid sha256 or file_id")
        total += int(size)
        if total > MAX_RUN_INPUT_BYTES:
            raise SandboxError("invalid_argument", "inputs are larger than this node accepts")
        out.append({"sha256": sha, "bytes": int(size), "file_id": fid})
    return out, grant


def _retry_after(value):
    """Seconds from a Retry-After header: whole seconds 1-30, else 1 (an HTTP date is not followed)."""
    try:
        s = int(str(value).strip())
    except ValueError:
        return 1.0
    return float(min(max(s, 1), MAX_RETRY_WAIT_S))


def fetch_run_inputs(gw, auth_headers, inputs, grant, stop, on_unauthorized):
    """Download the inputs of one job from the gateway; return their content in base64, in the signed order.

    Args:
        gw (httpx.Http): the gateway client (the node's own TLS settings apply).
        auth_headers (callable): returns the session's Authorization header dict.
        inputs (list[dict]): from parse_run_inputs.
        grant (str): the job's input_grant.
        stop (threading.Event): set when the node shuts down (ends a retry wait).
        on_unauthorized (callable): called on a 401 so the node registers again.
    Raises:
        SandboxError: ``aborted`` when an input changed, went away or is no longer granted (403, 404, 409, a size or
        digest mismatch); ``unavailable`` for an unreachable gateway, an expired session, repeated 429/503 or another
        status. Fixed texts only (CWE-209).
    Security: the read stops at the signed size plus one byte (CWE-400) and the content must match the signed size
    and SHA-256 (CWE-345); the grant goes only to the configured gateway, in a header (never in a URL or a log).
    """
    data = []
    for f in inputs:
        hdr = dict(auth_headers())
        hdr["X-P2P-Grant"] = grant
        timeout = 60.0 + f["bytes"] / MIN_FETCH_RATE
        attempt = 0
        while True:
            attempt += 1
            try:
                status, body, wait = gw.download("/v1/node/files/" + f["file_id"], hdr, f["bytes"], timeout)
            except (OSError, http.client.HTTPException):
                raise SandboxError("unavailable", "run inputs could not be downloaded")
            if status == 200:
                if len(body) != f["bytes"] or hashlib.sha256(body).hexdigest() != f["sha256"]:
                    raise SandboxError("aborted", "a run input changed or is no longer granted")
                data.append(base64.b64encode(body).decode("ascii"))
                break
            if status in (429, 503) and attempt < MAX_FETCH_ATTEMPTS:
                if stop.wait(_retry_after(wait)):
                    raise SandboxError("unavailable", "shutting down")
                continue
            if status == 401:
                on_unauthorized()
                raise SandboxError("unavailable", "gateway session expired")
            if status in (403, 404, 409):
                raise SandboxError("aborted", "a run input changed or is no longer granted")
            raise SandboxError("unavailable", "run inputs could not be downloaded")
    return data


def wall_timeout(body):
    """Seconds to wait for the runner: the job's wall_s (1-3600, default 3600) plus 30 s for packing the result."""
    w = body.get("wall_s")
    w = int(w) if isinstance(w, (int, float)) and not isinstance(w, bool) and 0 < w <= 3600 else 3600
    return float(w + 30)
