"""The ``eval_job`` worker of idle-time self-training (ADR-023 slices S2c and S2b, NODE-SPEC section 3.2).

Purpose: while the node is idle, run a few short fixed prompts the gateway sends against one model the node holds, at
temperature 0, and return the answers. The gateway scores them; the node never judges itself. This is the Python
port of the Go node's ``selftrain_eval.go``; both run the shared cases in ``spec/vectors.json`` (``self_training``).

Inputs: a signed ``eval_job{job_id, model_digest, tasks[{id, prompt}], max_tokens}`` (gateway-signed, still validated
here). Outputs: ``command_result{ok: true, eval: {model_digest, outputs[{id, text}], duration_ms}}`` or an error.
Trust boundaries: the prompts are gateway data; the answers are model output (untrusted text: capped, returned as
data, never executed or logged).

Security controls:
- refused before any handler unless the operator enabled ``self_training`` with kind ``eval`` (the gate in
  ``Node.handle_envelope``);
- the node must itself be ``idle_ready`` when the job arrives: every idle condition of ``selftrain.py`` has held for
  ``idle_after_s`` and the daily minute budget is not spent. The gateway's belief is never enough (NIST AC-3);
- one eval at a time; it honours ``allowed_models`` and ``mode: DISABLED`` and evaluates only a model that is already
  loaded: an eval never loads or unloads anything, and stops if the model is unloaded meanwhile (NIST AC-6, CM-7;
  CWE-636);
- bounded work: at most 16 tasks, 1000-byte prompts, 256 tokens per answer, 400 bytes of each answer returned, and
  the daily minute budget is charged whatever the outcome (CWE-400, CWE-770);
- preempted at once by real work: an inference job, a sandbox job, a background model load or shutdown closes the
  running request within about 100 ms (``aborted`` / ``preempted`` or ``shutdown``), well inside ``preempt_s``;
- stopped when the machine stops being idle: a fresh probe at most every 2 s ends the job with ``aborted`` /
  ``idle_lost`` when the user returns, the laptop is unplugged, the time window closes, the temperature cap or the
  daily budget is reached. CPU and GPU utilisation are not judged while the job runs, because the job is that load;
- each prompt has a 120 s deadline, so a stalled backend cannot hold the worker (NODE-SPEC 11);
- no files, no tools, no network, no sandbox: a plain Ollama generation (ADR-004).

Dependencies: standard library only.
"""
import datetime
import logging
import re
import threading
import time

from . import selftrain

log = logging.getLogger("p2pnode")

EVAL_MAX_TASKS = 16
EVAL_MAX_PROMPT_BYTES = 1000
EVAL_MAX_TOKENS = 256
EVAL_MAX_ANSWER_BYTES = 400
#: Longest one generation may take before the eval ends as ``unavailable`` (a module value so tests can shorten it).
EVAL_TASK_TIMEOUT_S = 120.0
#: How often a running eval looks for real work or shutdown; far inside ``preempt_s`` (minimum 1 s).
EVAL_PREEMPT_POLL_S = 0.1

_ID_RE = re.compile(r"[a-z0-9_]{1,32}")
_HEX64_RE = re.compile(r"[0-9a-f]{64}")
#: Idle blockers a running eval causes itself; they do not end it.
EVAL_OWN_LOAD = frozenset(("idle_work", "cpu_util", "gpu_util", "gpu_unknown_model_loaded"))
#: Idle blockers that mean real work arrived.
_REAL_WORK = frozenset(("active_jobs", "sandbox_busy", "auto_load"))


def parse_eval_job(body):
    """Validate the ``eval_job`` object of a command.

    :param body: the decoded object (anything else is refused).
    :returns: ``(digest, tasks, max_tokens)`` with ``tasks`` a list of ``(id, prompt)`` pairs, or None when the body
        is invalid (the caller answers ``invalid_argument``).

    SECURITY: allow-list validation of every field at the trust boundary (CWE-20). Patterns use ``fullmatch`` because
    ``$`` in Python also matches before a trailing newline. Sizes are counted in UTF-8 bytes, like every other node.
    bool is refused where a number is expected (it is an int subclass in Python, CWE-1287).
    """
    if not isinstance(body, dict):
        return None
    digest, tasks, max_tok = body.get("model_digest"), body.get("tasks"), body.get("max_tokens")
    if not isinstance(digest, str) or not _HEX64_RE.fullmatch(digest):
        return None
    if not isinstance(tasks, list) or not 1 <= len(tasks) <= EVAL_MAX_TASKS:
        return None
    max_tok = selftrain.whole_number(max_tok)
    if max_tok is None or not 1 <= max_tok <= EVAL_MAX_TOKENS:
        return None
    work, seen = [], set()
    for t in tasks:
        if not isinstance(t, dict):
            return None
        tid, prompt = t.get("id"), t.get("prompt")
        if not isinstance(tid, str) or not _ID_RE.fullmatch(tid) or tid in seen:
            return None
        if not isinstance(prompt, str) or not prompt:
            return None
        try:
            size = len(prompt.encode("utf-8"))
        except UnicodeEncodeError:
            return None  # an unpaired surrogate: not text a backend can be given
        if size > EVAL_MAX_PROMPT_BYTES:
            return None
        seen.add(tid)
        work.append((tid, prompt))
    return digest, work, max_tok


def cap_answer(text):
    """Turn what the backend generated into the ``text`` the node returns.

    Trimmed, valid UTF-8, at most 400 bytes; a character the cut would split is dropped whole, and the result is not
    trimmed again. SECURITY: the answer is model output, so it is bounded before it leaves the node (CWE-770).
    """
    data = text.strip().encode("utf-8", "ignore")  # "ignore" drops unpaired surrogates a JSON decoder may hand over
    if len(data) > EVAL_MAX_ANSWER_BYTES:
        data = data[:EVAL_MAX_ANSWER_BYTES]
    return data.decode("utf-8", "ignore")


def stop_reason(blockers):
    """Why a running eval must stop, given the tokens of a fresh idle probe; "" means keep going.

    Its own load (its slot, CPU, GPU, its loaded model on a host without a GPU figure) never stops it. Real work
    gives ``preempted``; any other condition that turned false gives ``idle_lost``.
    """
    for b in blockers:
        if b in EVAL_OWN_LOAD:
            continue
        return "preempted" if b in _REAL_WORK else "idle_lost"
    return ""


def probe_every_s(preempt_s):
    """How often a running eval takes a full idle probe: half of ``preempt_s``, between 0.5 s and 2 s (the probe may
    start a GPU vendor tool, so it is not taken on every 100 ms poll)."""
    return max(0.5, min(2.0, preempt_s / 2.0))


class EvalWorker:
    """Runs at most one ``eval_job`` at a time for a :class:`p2pnode.node.Node`."""

    def __init__(self, node):
        self.node = node
        # SECURITY: one idle job at a time; the lock is the slot (taken without waiting, CWE-770).
        self._busy = threading.Lock()
        self.thread = None  # the running worker thread, for a bounded join at shutdown

    def busy(self):
        """True while an eval runs."""
        return self._busy.locked()

    def _loaded(self, digest):
        """Whether the model with this digest is loaded right now (the node's own /api/ps reading)."""
        return any(m.get("digest") == digest for m in self.node._loaded())

    def stop_now(self, full, started):
        """Why running idle work must stop now ("" = keep going).

        The cheap part runs on every poll: shutdown, or real work (an inference job, a sandbox job, a background model
        load). With ``full`` it also takes a fresh idle probe. ``started`` (``time.perf_counter()`` seconds) is when
        the job began, so the minutes it has used so far count against the daily budget before they are booked.
        """
        n = self.node
        if n.stop.is_set():
            return "shutdown"
        if n.executor.active_jobs() > 0 or n._sandbox_busy.locked() or n._autoload_busy.is_set() \
                or n._model_busy.is_set():
            return "preempted"
        if not full:
            return ""
        p = n.idle_probe()
        p.minutes_used = n.idle.snapshot()[2] + (time.perf_counter() - started) / 60.0
        return stop_reason(selftrain.idle_blockers(n.cfg, p))

    def handle(self, cid, body):
        """Validate an ``eval_job``, start the worker in the background and answer when it ends.

        The checks run in the order NODE-SPEC section 3.2 fixes; every refusal is a fixed code and message.
        """
        n = self.node
        parsed = parse_eval_job(body)
        if parsed is None:
            n._result(cid, False, "invalid_argument", "invalid eval_job")
            return
        digest, work, max_tok = parsed
        if n.cfg["mode"] == "DISABLED":
            n._result(cid, False, "permission_denied", "disabled")
            return
        # The model is resolved from the node's own tag list by digest; the gateway's name is never trusted.
        try:
            tags = n.ollama.tags()
        except Exception:
            n._result(cid, False, "unavailable", "backend unavailable")
            return
        name = next((t["name"] for t in tags if t.get("digest") == digest and isinstance(t.get("name"), str)), None)
        if not name:
            n._result(cid, False, "not_found", "model not found")
            return
        if n.cfg["allowed_models"] and name not in n.cfg["allowed_models"]:
            n._result(cid, False, "permission_denied", "model_not_allowed")
            return
        # SECURITY: only a model that is loaded right now is evaluated. An eval never loads a model: loading goes
        # through load_model and its resource admission (NODE-SPEC section 4), and idle work must not change what
        # the node serves.
        if not self._loaded(digest):
            n._result(cid, False, "failed_precondition", "model_not_loaded")
            return
        if self.busy():
            n._result(cid, False, "resource_exhausted", "busy")
            return
        # SECURITY: the node must itself be idle_ready right now: its own readings, held for idle_after_s, with the
        # daily minute budget not spent. A gateway that sends early, or too often, is refused here (NIST AC-3,
        # CWE-400).
        ready, _ = n.idle.observe(n.cfg, n.idle_probe())
        if not ready:
            n._result(cid, False, "resource_exhausted", "not_idle")
            return
        if not self._busy.acquire(blocking=False):
            n._result(cid, False, "resource_exhausted", "busy")
            return
        self.thread = threading.Thread(target=self._run, args=(cid, digest, name, work, max_tok), name="eval-job", daemon=True)
        self.thread.start()

    def _run(self, cid, digest, name, work, max_tok):
        n = self.node
        # perf_counter, not monotonic: on Windows before Python 3.13 monotonic() moves in 15.6 ms steps, so a short
        # eval would book no time at all against max_minutes_per_day. Both clocks never go backwards.
        start = time.perf_counter()
        try:
            # The operator can see in the node's log when idle work ran and how it ended (NIST AU-2, AU-3). The model
            # name is the node's own tag, written with %r so control characters cannot forge a log line (CWE-117);
            # outcomes are fixed tokens; no prompt or answer text is logged (CWE-532).
            log.info("self-training: eval of %r started (%d tasks)", name, len(work))

            def end(ok, code=None, msg="", **extra):
                log.info("self-training: eval of %r ended after %.3f s: %s", name, time.perf_counter() - start,
                         "completed" if ok else "%s / %s" % (code, msg))
                n._result(cid, ok, code, msg, **extra)

            outs = []
            for tid, prompt in work:
                why = self.stop_now(True, start)
                if why:
                    return end(False, "aborted", why)
                # SECURITY: a generate call on an unloaded model would make Ollama load it. If the model was unloaded
                # since the job started (unload_model, an operator, memory pressure) the eval stops instead. The check
                # and the call are not atomic; the window is one request, and the load would still be of an allowed
                # model.
                if not self._loaded(digest):
                    return end(False, "aborted", "model_unloaded")
                text, why, failed = self._one(name, prompt, max_tok, start)
                if why:
                    return end(False, "aborted", why)
                if failed:
                    return end(False, "unavailable", "backend unavailable")
                outs.append({"id": tid, "text": text})
            took_ms = int((time.perf_counter() - start) * 1000)
            end(True, eval={"model_digest": digest, "outputs": outs, "duration_ms": took_ms})
        except Exception:
            log.exception("eval_job failed")
            n._result(cid, False, "internal", "command failed")
        finally:
            # Whatever the outcome, the time spent counts against the operator's daily budget.
            n.idle.spend(datetime.datetime.now().strftime("%Y-%m-%d"), (time.perf_counter() - start) / 60.0)
            self._busy.release()

    def _one(self, model, prompt, max_tok, started):
        """Run one prompt. Returns ``(text, why, failed)``: the capped answer, or the reason it was stopped
        (``stop_now``), or ``failed`` true for a backend error or the per-task deadline.

        A watcher thread closes the request itself, so stopping does not wait for the model's next token.
        """
        n = self.node
        stream = n.ollama.generate_stream(model, prompt, max_tok)
        lock = threading.Lock()
        state = {"why": "", "timeout": False}  # written by the watcher, read after it ended; guarded by lock
        done = threading.Event()

        def watch():
            deadline = time.monotonic() + EVAL_TASK_TIMEOUT_S
            every, last_full = probe_every_s(n.cfg["self_training"]["preempt_s"]), time.monotonic()
            while not done.wait(EVAL_PREEMPT_POLL_S):
                now = time.monotonic()
                if now >= deadline:
                    with lock:
                        state["timeout"] = True
                    stream.abort()
                    return
                full = now - last_full >= every
                if full:
                    last_full = now
                try:
                    why = self.stop_now(full, started)
                except Exception:
                    log.exception("idle probe failed")
                    why = "idle_lost"  # SECURITY: a probe that cannot be taken ends idle work (fail closed, CWE-636)
                if why:
                    with lock:
                        state["why"] = why
                    stream.abort()
                    return

        watcher = threading.Thread(target=watch, name="eval-watch", daemon=True)
        watcher.start()
        parts, size, failed = [], 0, False
        chunks = iter(stream)
        try:
            for ch in chunks:
                if not isinstance(ch, dict):
                    raise ValueError("backend line is not an object")
                piece = ch.get("response")
                if isinstance(piece, str):
                    parts.append(piece)
                    size += len(piece.encode("utf-8", "ignore"))
                # SECURITY: stop reading once far more than the returned 400 bytes arrived (a backend ignoring
                # num_predict).
                if ch.get("done") is True or size >= 8 * EVAL_MAX_ANSWER_BYTES:
                    break
        except Exception:
            failed = True  # which error is not interesting to the gateway; the cause is in `state` when we made it
        finally:
            chunks.close()  # closes the connection even when the loop left early
            done.set()
            watcher.join()
        with lock:
            why, timed_out = state["why"], state["timeout"]
        if why:
            return "", why, False
        if failed or timed_out:
            return "", "", True
        return cap_answer("".join(parts)), "", False
