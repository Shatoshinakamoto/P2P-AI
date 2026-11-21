"""Minimal Ollama HTTP client (tags/ps/load/unload/pull/chat/generate). Talks only to the configured ollama_url."""
import json
import socket
import threading
import time

from . import model_info, netpolicy
from .breaker import Breaker
from .httpx import AbortableStream, Http

PULL_IDLE_S = 1800  # NODE-SPEC 4.1: longest a pull may go without data
EMBED_IDLE_S = 120  # NODE-SPEC 3.2 "Embeddings": longest an embed request may go without data
#: /api/tags and /api/ps run on the heartbeat loop (worker_status) and before a job is acknowledged (the policy check),
#: so one read may take at most STATUS_TIMEOUT_S; when it times out, the last good answer is used if it is at most
#: STATUS_STALE_S old, and for STATUS_RETRY_S after a timeout that answer is used without asking the backend again (so
#: one job's policy check, which reads both, never waits more than one timeout). The first real-model load runs of
#: 2026-11-17 saw heartbeats come about 20 s late while a model was busy, and the gateway then failed the node's jobs
#: (busy keep-alive). STATUS_COLD_TIMEOUT_S bounds a read when no usable cached answer exists (first read, or the
#: cache is older than STATUS_STALE_S): cutting that read short would leave the node with nothing. The PC re-run of
#: 2026-11-21 showed it: Ollama with 54 installed models took about 2.3 s for every /api/tags, no read ever finished,
#: and the node never loaded or advertised a model. Module values so tests can shorten them.
STATUS_TIMEOUT_S = 2
STATUS_COLD_TIMEOUT_S = 30
STATUS_STALE_S = 60
STATUS_RETRY_S = 2


# Bounds of the optional "format" schema of run_inference (NODE-SPEC section 4).
MAX_FORMAT_BYTES = 16 << 10
MAX_FORMAT_DEPTH = 8


def _json_depth(v, depth=1):
    """Nesting depth of a decoded JSON value; stops once it passes MAX_FORMAT_DEPTH."""
    if depth > MAX_FORMAT_DEPTH:
        return depth
    children = v.values() if isinstance(v, dict) else v if isinstance(v, list) else ()
    return max([depth] + [_json_depth(c, depth + 1) for c in children])


def chat_format(v):
    """Check the optional ``format`` of a run_inference command; return the JSON Schema object for Ollama or None.

    SECURITY: the schema comes from the gateway (a signed command, but still input). Ollama compiles it into a
    grammar, and a huge or deeply nested schema makes that expensive, so it is bounded in size and depth and anything
    else (a string, a list, an oversized object) is dropped rather than forwarded (CWE-20, CWE-400, CWE-770). A dropped
    format only means the answer is not constrained; the gateway validates every tool call itself.
    """
    if not isinstance(v, dict) or not v or _json_depth(v) > MAX_FORMAT_DEPTH:
        return None
    try:
        if len(json.dumps(v)) > MAX_FORMAT_BYTES:
            return None
    except (TypeError, ValueError):
        return None
    return v


class OllamaClient:
    def __init__(self, base_url, timeout=600, allow_remote=False):
        """:param allow_remote: config ``ollama_allow_remote``; the NODE-SPEC 10.1 address policy is always on."""
        # SECURITY: config-time URL check, then a connect-time check of every resolved address (CWE-918).
        netpolicy.check_url(base_url, allow_remote)
        # One breaker for every client of this backend (breaker.py): after a failed connect they all fail at once
        # until a probe through a breaker-less client with the same address policy reaches the backend again.
        probe = Http(base_url, timeout=10, addr_policy=allow_remote)
        self.breaker = Breaker(lambda: probe.json("GET", "/api/version"))
        b = self.breaker
        self.h = Http(base_url, timeout=timeout, addr_policy=allow_remote, breaker=b)
        # SECURITY: pulls get a longer socket idle limit (Ollama is silent while it checksums a large download); a
        # stalled pull still fails instead of holding the model lock forever (CWE-400; NODE-SPEC 4.1).
        self.pc = Http(base_url, timeout=PULL_IDLE_S, addr_policy=allow_remote, breaker=b)
        # SECURITY: embed requests get a shorter idle limit, so a stalled backend frees the job slot (CWE-400).
        self.ec = Http(base_url, timeout=EMBED_IDLE_S, addr_policy=allow_remote, breaker=b)
        # SECURITY: model_info asks get a 10 s idle limit, so a stalled backend frees the slot (CWE-400).
        self.sc = Http(base_url, timeout=model_info.TIMEOUT_S, addr_policy=allow_remote, breaker=b)
        # SECURITY: status reads (tags, ps) get STATUS_TIMEOUT_S, so a slow backend cannot hold up the heartbeat or a
        # job acknowledgement (CWE-400). Same address policy and breaker.
        self.qc = Http(base_url, timeout=STATUS_TIMEOUT_S, addr_policy=allow_remote, breaker=b)
        # SECURITY: a status read with no cached answer to fall back on gets STATUS_COLD_TIMEOUT_S, still bounded
        # (CWE-400); it only applies while the node has no reading at all.
        self.qcold = Http(base_url, timeout=STATUS_COLD_TIMEOUT_S, addr_policy=allow_remote, breaker=b)
        self._status_lock = threading.Lock()
        self._status = {}  # path -> (monotonic time, decoded answer) of the last good read
        self._status_timeout_at = {}  # path -> monotonic time of the last read that timed out

    def down(self):
        """True while the backend is treated as unreachable (breaker.py)."""
        return self.breaker.is_open()

    def _status_read(self, path):
        """GET ``path`` (``/api/tags`` or ``/api/ps``) within STATUS_TIMEOUT_S and remember the answer.

        While no usable answer is cached the read gets STATUS_COLD_TIMEOUT_S instead, since there is nothing to fall
        back on.

        On a read timeout the last good answer is returned when it is at most STATUS_STALE_S old, and for STATUS_RETRY_S
        after that timeout the same answer is returned without a new read; any other error (backend down, breaker
        open, a connect that timed out) is raised at once, as before, so a dead backend still fails fast.
        Security: bounded wait (CWE-400); the cached answer is this node's own earlier reading, never older than
        STATUS_STALE_S, and the policy still checks every job against it (NIST AC-3).
        """
        now = time.monotonic()
        with self._status_lock:
            hit = self._status.get(path)
            timed_out = self._status_timeout_at.get(path)
        fresh_enough = hit is not None and now - hit[0] <= STATUS_STALE_S
        if fresh_enough and timed_out is not None and now - timed_out < STATUS_RETRY_S and not self.breaker.is_open():
            return hit[1]  # the backend was too slow a moment ago: do not wait for it again yet
        try:
            r = (self.qc if fresh_enough else self.qcold).json("GET", path)
        except (TimeoutError, socket.timeout):  # the same class since Python 3.10
            with self._status_lock:
                self._status_timeout_at[path] = time.monotonic()
            # A timeout while CONNECTING trips the breaker (httpx.Http._socket): the backend is unreachable, not just
            # slow, so it is raised like any other outage instead of hiding behind the cached answer. Windows answers
            # a connect to a closed loopback port only after about 2 s of retries, which is longer than
            # STATUS_TIMEOUT_S, so without this check a stopped Ollama looked alive there for STATUS_STALE_S.
            # SECURITY: the node never advertises models from a backend it cannot reach (fail closed, NIST SI-17).
            if fresh_enough and not self.breaker.is_open():
                return hit[1]
            raise
        with self._status_lock:
            self._status[path] = (time.monotonic(), r)
            self._status_timeout_at.pop(path, None)
        return r

    def tags(self):
        r = self._status_read("/api/tags")
        return [{"name": m.get("name") or m.get("model"), "digest": (m.get("digest") or "").lower(),
                 "size": m.get("size", 0)} for m in r.get("models", [])]

    def ps(self):
        r = self._status_read("/api/ps")
        return [{"name": m.get("name") or m.get("model"), "digest": (m.get("digest") or "").lower(),
                 "vram_bytes": m.get("size_vram", 0), "size": m.get("size", 0)} for m in r.get("models", [])]

    def load(self, name):
        self.h.json("POST", "/api/generate", {"model": name, "prompt": "", "keep_alive": -1, "stream": False})

    def unload(self, name):
        self.h.json("POST", "/api/generate", {"model": name, "prompt": "", "keep_alive": 0, "stream": False})

    def pull(self, name):
        self.h.json("POST", "/api/pull", {"model": name, "stream": False})

    def pull_stream(self, name):
        """Yield the /api/pull progress objects (NODE-SPEC section 4.1). Closing the generator closes the connection,
        which makes Ollama stop the download."""
        return self.pc.stream_lines("POST", "/api/pull", {"model": name, "stream": True})

    def embed(self, name, req):
        """POST /api/embed for the loaded model ``name`` with the fields ``embed.parse`` allowed. Returns the decoded
        answer; the body is read through the client's 64 MiB bound (CWE-400) and checked by ``embed.pack``."""
        return self.ec.json("POST", "/api/embed", dict(req, model=name))

    def show(self, name):
        """POST /api/show for the model ``name`` (NODE-SPEC 3.2 "Model metadata"). Returns the decoded answer, read
        through a 4 MiB bound (CWE-400) and reduced by ``model_info.reduce``."""
        return self.sc.json("POST", "/api/show", {"model": name}, limit=model_info.MAX_BYTES)

    def delete(self, name):
        """Remove an installed model (used when a finished pull leaves the models above the disk quota)."""
        self.h.json("DELETE", "/api/delete", {"model": name})

    def stream(self, name, cmd, num_predict):
        """Yield Ollama chunks for a run_inference command body. Uses /api/chat when messages/tools are given.

        :param num_predict: the output-token cap from ``executor.output_token_limit`` (an int >= 1). It is always
            sent, because Ollama's own default is to generate until the model stops (CWE-770).
        """
        opts = cmd.get("options") or {}
        options = {"num_predict": int(num_predict)}
        if opts.get("temperature") is not None:
            options["temperature"] = float(opts["temperature"])
        if opts.get("context_tokens"):
            options["num_ctx"] = int(opts["context_tokens"])
        if cmd.get("messages") or cmd.get("tools"):
            body = {"model": name, "messages": cmd.get("messages") or [{"role": "user", "content": cmd["prompt"]}],
                    "stream": True, "keep_alive": -1, "options": options}
            if cmd.get("tools"):
                body["tools"] = cmd["tools"]
            # NODE-SPEC section 4: an optional JSON Schema that constrains the answer (Ollama structured outputs).
            fmt = chat_format(cmd.get("format"))
            if fmt is not None:
                body["format"] = fmt
            return self.h.stream_lines("POST", "/api/chat", body)
        body = {"model": name, "prompt": cmd["prompt"], "stream": True, "keep_alive": -1, "options": options}
        return self.h.stream_lines("POST", "/api/generate", body)

    def generate_stream(self, name, prompt, num_predict):
        """Return an abortable stream of one plain /api/generate answer for the idle eval worker (selftrain_eval.py).

        Fixed sampling (temperature 0, seed 42) and a hard output cap; no tools, no files. ``keep_alive`` stays -1
        like every other call of this node, so an eval never shortens the life of a loaded model. The caller ends
        the request with ``abort()`` (preemption, per-task deadline).

        SECURITY: ``num_predict`` is always sent, because Ollama's own default is to generate until the model stops
        (CWE-770). The request goes through the same address policy as every other Ollama call (CWE-918).
        """
        return AbortableStream(self.h, "POST", "/api/generate", {
            "model": name, "prompt": prompt, "stream": True, "keep_alive": -1,
            "options": {"num_predict": int(num_predict), "temperature": 0.0, "seed": 42}})

    def alive(self):
        try:
            self.h.json("GET", "/api/version")
            return True
        except Exception:
            return False
