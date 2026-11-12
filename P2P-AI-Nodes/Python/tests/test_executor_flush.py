"""Tests for the last tokens of a generation (p2pnode/executor.py Executor.run, NODE-SPEC 3.3).

Purpose: a backend stream that ends without a done chunk used to leave its last few tokens unsent while the
completed event's result_sha256 still covered them. Since 2026-11-12 the gateway fails a job whose received text
does not match result_sha256 (it used to return the cut-off text as a success), so the node must send every token.

Security: the gateway's check is an integrity control (CWE-354, NIST SI-7); these tests make sure an honest node
always passes it. A fake backend is used; no network, no secrets.
"""
import hashlib
import unittest

from p2pnode import config
from p2pnode.executor import Executor


class FakeOllama:
    """Yields the given chunks for any job, as Ollama.stream does."""

    def __init__(self, chunks):
        self.chunks = chunks

    def stream(self, name, cmd, num_predict):
        yield from self.chunks


def run(chunks, max_tokens=64):
    events = []
    cfg = dict(config.DEFAULTS)
    ex = Executor(cfg, FakeOllama(chunks), lambda job_id, ev: events.append(ev))
    if ex.admit("j1") is not None:
        raise AssertionError("job not admitted")
    ex.run("j1", "m", {"prompt": "hi", "options": {"max_tokens": max_tokens}})
    text = "".join(e.get("token", "") for e in events if e.get("type") == "token")
    return events[-1], text


class LastTokensTest(unittest.TestCase):
    def check(self, done, text, want):
        self.assertEqual(done["type"], "completed")
        self.assertEqual(text, want)
        self.assertEqual(done["result_sha256"], hashlib.sha256(want.encode()).hexdigest())

    def test_stream_without_done_chunk_sends_its_last_tokens(self):
        done, text = run([{"response": "a"}, {"response": "b"}, {"response": "c"}])
        self.check(done, text, "abc")

    def test_stream_with_done_chunk(self):
        done, text = run([{"response": "a"}, {"response": "b", "done": True, "eval_count": 2}])
        self.check(done, text, "ab")

    def test_token_cap_sends_each_token_once(self):
        done, text = run([{"response": t} for t in "abcdef"], max_tokens=3)
        self.check(done, text, "abc")


if __name__ == "__main__":
    unittest.main()
