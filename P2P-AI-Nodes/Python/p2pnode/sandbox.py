"""Forward gateway-signed ``run_job`` and ``cancel_run`` commands to a p2psandbox runner (NODE-SPEC section 3.2).

Purpose: the Python counterpart of the Go node's ``sandbox_client.go`` (docs/features/sandbox-runner.md). The node
never runs job code itself. With ``sandbox_socket`` set it passes the gateway's signed envelope, unchanged, over a Unix
socket to the runner container, which verifies the signature again and runs the steps; the node relays the evidence to
the gateway as the command result. Without ``sandbox_socket`` every ``run_job`` is refused.

Inputs and outputs: the envelope (verified by ``crypto.EnvelopeVerifier`` before it gets here) goes out; the runner's
JSON answer comes back and is treated as untrusted data: size-bounded here and re-validated by the gateway.

Trust boundaries: gateway -> node (signed envelope), node -> runner (a local Unix socket shared with a separate,
locked-down container). This module opens no network connection.

Security controls: opt-in only (NIST CM-7, deny by default); the node's mode and origin policy apply as for
``run_inference``; one forwarded job at a time (CWE-770); bounded answers (CWE-770); fixed error codes, never the
runner's raw output, in failures (CWE-209). Not supported here (and not advertised in ``node_features``, so the gateway
does not send them): inputs by reference and workspace snapshots; a job that carries them is refused.

Dependencies: Python standard library only (``http.client``, ``socket``, ``json``).
"""
import http.client
import json
import socket

# The runner's answer: evidence plus a base64 zip (default limits give about 20 MiB; room for raised limits).
MAX_RUN_RESPONSE = 96 << 20
# GET /v1/sandbox/info and POST /v1/sandbox/cancel answers are small.
MAX_SMALL_RESPONSE = 64 << 10
# A cancel only signals the running job; a slow answer means the runner is stuck.
CANCEL_TIMEOUT_S = 10.0
INFO_TIMEOUT_S = 3.0
# Error codes the runner may report that are passed on to the gateway; anything else becomes "internal".
VALID_CODES = frozenset({"invalid_argument", "permission_denied", "unauthenticated", "expired", "replay",
                         "resource_exhausted", "internal", "unavailable"})
# Mode -> origins it serves, as for run_inference (the Go node's policy.go originAllowed). PUBLIC serves anyone.
ORIGIN_ALLOWED = {"PRIVATE": ("owner",), "TRUSTED": ("owner", "trusted"), "ADMIN_ONLY": ("admin",)}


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

    def run(self, envelope, timeout):
        """Forward a signed run_job envelope; return {"evidence", "artifact_zip_b64"} or raise SandboxError.

        Security: the envelope is passed unchanged, so the runner verifies the gateway's signature itself (CWE-345).
        On a refusal only a known code passes through, and the runner's message only when it is short (its messages
        are fixed texts; CWE-209).
        """
        status, out = self._call("POST", "/v1/sandbox/run", {"envelope": envelope}, timeout, MAX_RUN_RESPONSE)
        if out.get("ok") is not True or status != 200:
            code, msg = "internal", "sandbox refused the job"
            em = out.get("error")
            if isinstance(em, dict):
                if em.get("code") in VALID_CODES:
                    code = em["code"]
                if isinstance(em.get("message"), str) and len(em["message"]) <= 200:
                    msg = em["message"]
            raise SandboxError(code, msg)
        return {"evidence": out.get("evidence"), "artifact_zip_b64": out.get("artifact_zip_b64")}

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
    (PRIVATE serves owner, TRUSTED owner|trusted, ADMIN_ONLY admin, PUBLIC anyone; NIST AC-3). Inputs by reference and
    workspace snapshots are refused here because this node does not implement them (it does not list them in
    ``node_features``, so a correct gateway never sends them).
    """
    if not cfg.get("sandbox_socket"):
        return "permission_denied", "sandbox_disabled"
    mode = cfg.get("mode", "PUBLIC")
    if mode == "DISABLED":
        return "permission_denied", "disabled"
    allowed = ORIGIN_ALLOWED.get(mode)
    if allowed is not None and (body.get("origin") or "public") not in allowed:
        return "permission_denied", "origin_denied"
    if body.get("inputs"):
        return "failed_precondition", "inputs by reference are not supported on this node"
    if body.get("workspace") is not None:
        return "failed_precondition", "workspace sync is off on this node"
    return None


def wall_timeout(body):
    """Seconds to wait for the runner: the job's wall_s (1-3600, default 3600) plus 30 s for packing the result."""
    w = body.get("wall_s")
    w = int(w) if isinstance(w, (int, float)) and not isinstance(w, bool) and 0 < w <= 3600 else 3600
    return float(w + 30)
