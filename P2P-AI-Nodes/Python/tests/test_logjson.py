"""Tests of the opt-in JSON logs (p2pnode/logjson.py, PRC-B-17): one line per record, fields ts/level/msg,
log injection (CR/LF/control chars/quotes) cannot forge a second line (CWE-117), no traceback is emitted (CWE-532),
and only P2P_NODE_LOG_JSON=1 or the flag enables the mode."""
import io
import json
import logging
import os
import sys
import unittest
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
from p2pnode import logjson  # noqa: E402


def _emit(fn):
    buf = io.StringIO()
    logjson.configure(True, buf)
    try:
        fn(logging.getLogger("t"))
    finally:
        logging.getLogger().handlers[:] = []
    return buf.getvalue()


class LogJsonTest(unittest.TestCase):
    def test_fields(self):
        out = _emit(lambda l: l.warning("hello %s", "x"))
        o = json.loads(out)
        self.assertEqual(set(o), {"ts", "level", "msg"})
        self.assertEqual((o["level"], o["msg"]), ("warn", "hello x"))
        self.assertRegex(o["ts"], r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$")

    def test_injection_is_one_line(self):
        evil = 'a"\r\n{"ts":"x","level":"error","msg":"forged"}\x00\x1b[31m\u2028'
        out = _emit(lambda l: l.info("peer said %s", evil))
        self.assertEqual(out.count("\n"), 1)
        self.assertEqual(json.loads(out)["msg"], "peer said " + evil)  # round-trips, nothing was dropped
        for ch in "\r\x00\x1b\u2028":
            self.assertNotIn(ch, out)

    def test_no_traceback(self):
        def f(l):
            try:
                raise ValueError("secret-token")
            except ValueError:
                l.exception("failed")
        out = _emit(f)
        self.assertNotIn("secret-token", out)
        self.assertNotIn("Traceback", out)

    def test_wanted_allow_list(self):
        with mock.patch.dict(os.environ, {"P2P_NODE_LOG_JSON": "yes"}):
            self.assertFalse(logjson.wanted(False))
        with mock.patch.dict(os.environ, {"P2P_NODE_LOG_JSON": "1"}):
            self.assertTrue(logjson.wanted(False))
        with mock.patch.dict(os.environ, {}, clear=True):
            self.assertFalse(logjson.wanted(False))
            self.assertTrue(logjson.wanted(True))


if __name__ == "__main__":
    unittest.main()
