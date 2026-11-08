"""Job executor: validation, decompression, rate limiting, streaming from Ollama (NODE-SPEC sections 3.2, 3.3, 6, 7).

Security controls: job admission limits (token bucket, concurrency), prompt size caps, and the output-token cap
(``output_token_limit``; NODE-SPEC 7, vectors ``max_tokens``), which bounds how long one job can hold the GPU no
matter what the gateway asks for (CWE-770, NIST SP 800-53 SC-6).
"""
import math
import threading
import time

from . import compression


class RateLimiter:
    """Token bucket, thread-safe. SECURITY: bounds job admission regardless of gateway behaviour (CWE-770)."""

    def __init__(self, per_min, clock=time.monotonic):
        self.cap = float(per_min)
        self.tokens = float(per_min)
        self.rate = per_min / 60.0
        self.clock = clock
        self.last = clock()
        self.lock = threading.Lock()

    def allow(self):
        with self.lock:
            now = self.clock()
            self.tokens = min(self.cap, self.tokens + (now - self.last) * self.rate)
            self.last = now
            if self.tokens >= 1:
                self.tokens -= 1
                return True
            return False


def prepare_prompt(body, cfg):
    """Return (prompt, error_message). Inflates compressed prompt/files with caps and verifies file hashes."""
    limit = cfg["max_decompressed_bytes"]
    total = cfg["max_prompt_bytes"]
    prompt = body.get("prompt", "")
    if body.get("prompt_gzip_b64"):
        prompt = compression.decompress_b64(body["prompt_gzip_b64"], limit).decode("utf-8", "strict")
    parts = [prompt]
    for f in body.get("files") or []:
        data = compression.decompress_b64(f.get("gzip_b64", ""), limit)
        if f.get("sha256") and compression.sha256_hex(data) != f["sha256"]:
            raise compression.CompressionError("file hash mismatch")
        parts.append("\n\n[file: %s]\n%s" % (str(f.get("name", ""))[:128], data.decode("utf-8", "replace")))
    out = "".join(parts)
    if len(out.encode("utf-8")) > total:
        raise compression.CompressionError("prompt too large")
    if not body.get("messages") and not out.strip():
        raise compression.CompressionError("empty prompt")
    return out


class OptionsError(ValueError):
    """``options`` in a run_inference body is invalid. ``str(err)`` is safe to return to the gateway."""


def output_token_limit(options, limit):
    """Return the number of tokens this job may generate (NODE-SPEC section 7, vectors ``max_tokens``).

    :param options: the ``options`` object of the run_inference body (``None`` when absent).
    :param limit: config ``max_output_tokens`` (already validated, 1-1048576).
    :returns: ``limit`` when ``options.max_tokens`` is absent or null, else ``min(max_tokens, limit)``.
    :raises OptionsError: ``options`` is not an object, or ``max_tokens`` is not a whole number >= 1.

    Security: the gateway (and the client behind it) chooses ``max_tokens``; the node caps it with its own limit so
    a huge or negative value (Ollama treats -1 as "no limit") cannot keep the GPU busy forever (CWE-770). The type
    checks are strict, so ``true``, ``"100"`` and ``5.5`` are refused rather than coerced (CWE-1287).
    """
    if options is None:
        options = {}
    if not isinstance(options, dict):
        raise OptionsError("options must be an object")
    value = options.get("max_tokens")
    if value is None:
        return limit
    # SECURITY: bool is an int subclass in Python, so refuse it explicitly before the numeric checks.
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        raise OptionsError("options.max_tokens must be a whole number")
    if isinstance(value, float) and (not math.isfinite(value) or not value.is_integer()):
        raise OptionsError("options.max_tokens must be a whole number")
    if value < 1:
        raise OptionsError("options.max_tokens must be at least 1")
    return int(min(value, limit))


class Executor:
    def __init__(self, cfg, ollama, emit):
        self.cfg, self.ollama, self.emit = cfg, ollama, emit
        self.limiter = RateLimiter(cfg["rate_limit_per_min"])
        self.active = {}
        self.lock = threading.Lock()
        self.counters = {"jobs_ok": 0, "jobs_failed": 0, "jobs_rejected": 0}

    def admit(self, job_id):
        """Return error code or None; registers job as active."""
        with self.lock:
            if len(self.active) >= self.cfg["max_concurrent_jobs"] or job_id in self.active:
                self.counters["jobs_rejected"] += 1
                return "resource_exhausted"
        if not self.limiter.allow():
            self.counters["jobs_rejected"] += 1
            return "resource_exhausted"
        with self.lock:
            self.active[job_id] = threading.Event()
        return None

    def cancel(self, job_id):
        with self.lock:
            ev = self.active.get(job_id)
        if ev:
            ev.set()

    def active_jobs(self):
        with self.lock:
            return len(self.active)

    def run(self, job_id, model_name, body):
        """Execute an admitted job; always emits a terminal event and releases the slot."""
        cancel = self.active.get(job_id) or threading.Event()
        try:
            self.emit(job_id, {"type": "scheduled"})
            try:
                body = dict(body, prompt=prepare_prompt(body, self.cfg))
                # SECURITY: checked before Ollama is called; the result is always sent as num_predict (CWE-770).
                limit = output_token_limit(body.get("options"), self.cfg["max_output_tokens"])
            except (compression.CompressionError, UnicodeDecodeError, OptionsError) as e:
                self._fail(job_id, "invalid_argument", str(e))
                return
            text, tokens, pending, last = [], 0, [], time.monotonic()
            tool_calls = []
            chunks = None
            try:
                chunks = self.ollama.stream(model_name, body, limit)
                for chunk in chunks:
                    if cancel.is_set():
                        self._fail(job_id, "cancelled", "job cancelled")
                        return
                    msg = chunk.get("message") or {}
                    tok = chunk.get("response") or msg.get("content") or ""
                    if msg.get("tool_calls"):
                        tool_calls.extend(msg["tool_calls"])
                        self.emit(job_id, {"type": "token", "token": "", "tool_calls": msg["tool_calls"]})
                    if tok:
                        text.append(tok)
                        pending.append(tok)
                        tokens += 1
                    if pending and (len(pending) >= 8 or time.monotonic() - last > 0.2 or chunk.get("done")):
                        self.emit(job_id, {"type": "token", "token": "".join(pending)})
                        pending, last = [], time.monotonic()
                    if chunk.get("done"):
                        tokens = chunk.get("eval_count", tokens)
                        break
                    if tokens >= limit:
                        # SECURITY: the backend ignored num_predict; stop reading so the cap still holds (CWE-770).
                        if pending:
                            self.emit(job_id, {"type": "token", "token": "".join(pending)})
                        break
            except Exception:
                self._fail(job_id, "internal", "inference backend error")  # SECURITY: no internals leaked
                return
            finally:
                # Closing the generator closes the HTTP connection, so Ollama sees the client go away.
                if chunks is not None and hasattr(chunks, "close"):
                    chunks.close()
            result = "".join(text)
            ev = {"type": "completed", "tokens": tokens, "result_sha256": compression.sha256_hex(result.encode())}
            raw = result.encode()
            if self.cfg["compress_results"] and len(raw) >= self.cfg["compress_min_bytes"]:
                ev["result_gzip_b64"] = compression.compress_b64(raw)
            self.emit(job_id, ev)
            self.counters["jobs_ok"] += 1
        finally:
            with self.lock:
                self.active.pop(job_id, None)

    def _fail(self, job_id, code, msg):
        self.counters["jobs_failed"] += 1
        self.emit(job_id, {"type": "error", "error": {"code": code, "message": msg}})
