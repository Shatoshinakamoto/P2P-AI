"""Tests for scripts/toolcall_scorecard.py against a fake Ollama: scoring, text calls, bad input, no redirects."""
import contextlib
import io
import json
import os
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import toolcall_scorecard as sc  # noqa: E402

DOC = sc.load_tasks(sc.DEFAULT_TASKS)
BY_PROMPT = {t["prompt"]: t for t in DOC["tasks"]}
MODE = {"v": "perfect"}
SEEN = []


def example_args(task, tool):
    """Arguments that satisfy a task's checks and the tool's required fields."""
    args = {}
    for field, rule in (task["expect"].get("args") or {}).items():
        args[field] = rule.get("eq", rule.get("contains"))
    schema = next(t["parameters"] for t in DOC["tools"] if t["name"] == tool)
    for field in schema.get("required") or []:
        if field not in args:
            enum = schema["properties"][field].get("enum")
            args[field] = enum[0] if enum else "x"
    return args


class FakeOllama(BaseHTTPRequestHandler):
    """Answers /api/chat like a model that is perfect, always calls a tool, writes calls as text, or redirects."""
    protocol_version = "HTTP/1.0"

    def log_message(self, *a):
        pass

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)))
        SEEN.append(body)
        if MODE["v"] == "redirect":
            self.send_response(302)
            self.send_header("Location", "http://127.0.0.1:9/elsewhere")
            self.end_headers()
            return
        msgs = body["messages"]
        task = BY_PROMPT[msgs[1]["content"]]
        second = any(m["role"] == "tool" for m in msgs)
        want = task["then"]["tool"] if second else task["expect"]["tool"]
        msg = {"role": "assistant", "content": "plain answer"}
        if MODE["v"] == "always_read":
            msg = {"role": "assistant", "content": "", "tool_calls": [{"function": {"name": "read_file", "arguments": {"path": "a.txt"}}}]}
        elif want is not None:
            args = example_args(task, want) if not second else example_args({"expect": {}}, want)
            if MODE["v"] == "text":
                msg = {"role": "assistant", "content": "```json\n" + json.dumps({"name": want, "arguments": args}) + "\n```"}
            elif MODE["v"] == "string_args":
                msg = {"role": "assistant", "content": "", "tool_calls": [{"function": {"name": want, "arguments": json.dumps(args)}}]}
            else:
                msg = {"role": "assistant", "content": "", "tool_calls": [{"function": {"name": want, "arguments": args}}]}
        out = json.dumps({"message": msg, "done": True}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(out)


class ScorecardTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.srv = ThreadingHTTPServer(("127.0.0.1", 0), FakeOllama)
        threading.Thread(target=cls.srv.serve_forever, daemon=True).start()
        cls.url = f"http://127.0.0.1:{cls.srv.server_address[1]}"

    @classmethod
    def tearDownClass(cls):
        cls.srv.shutdown()

    def run_main(self, mode, *extra):
        MODE["v"] = mode
        del SEEN[:]
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = sc.main(["--model", "qwen2.5:3b", "--ollama-url", self.url, "--timeout", "5", *extra])
        return rc, out.getvalue(), err.getvalue()

    def test_task_file(self):
        kinds = [t["kind"] for t in DOC["tasks"]]
        self.assertEqual(len(kinds), 30)
        self.assertEqual({k: kinds.count(k) for k in sc.KINDS}, {"select": 10, "args": 8, "chain": 4, "decline": 8})
        self.assertEqual(len({t["id"] for t in DOC["tasks"]}), 30)

    def test_save_score_writes_gate_file(self):
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "scores.json")
            rc, _, _ = self.run_main("perfect", "--json", "--save-score", path)
            self.assertEqual(rc, 0)
            with open(path, encoding="utf-8") as f:
                self.assertEqual(json.load(f), {"version": 1, "models": {"qwen2.5:3b": 100.0}})
            if os.name != "nt":
                self.assertEqual(os.stat(path).st_mode & 0o777, 0o600)
            sc.save_score(path, "llama3.2:1b", 31.25)  # a second model is merged in
            with open(path, encoding="utf-8") as f:
                self.assertEqual(json.load(f)["models"], {"qwen2.5:3b": 100.0, "llama3.2:1b": 31.2})

    def test_save_score_refuses_bad_files(self):
        with tempfile.TemporaryDirectory() as d:
            bad = os.path.join(d, "bad.json")
            with open(bad, "w", encoding="utf-8") as f:
                json.dump({"version": 1, "models": {"m:1b": 150}}, f)
            with self.assertRaises(sc.UsageError):
                sc.save_score(bad, "m:1b", 50)
            with open(bad, "w", encoding="utf-8") as f:
                json.dump({"version": 1, "models": {}, "extra": 1}, f)
            with self.assertRaises(sc.UsageError):
                sc.save_score(bad, "m:1b", 50)
            if hasattr(os, "symlink"):
                link = os.path.join(d, "link.json")
                os.symlink(bad, link)
                with self.assertRaises(sc.UsageError):
                    sc.save_score(link, "m:1b", 50)
            rc, _, err = self.run_main("perfect", "--only", "select", "--save-score", os.path.join(d, "s.json"))
            self.assertEqual(rc, 2)
            self.assertIn("--only", err)

    def test_perfect_model_scores_100(self):
        rc, out, _ = self.run_main("perfect", "--json")
        rep = json.loads(out)
        self.assertEqual((rc, rep["score"]["percent"], rep["score"]["text_calls"]), (0, 100.0, 0))
        # Temperature 0, no streaming, all tools offered, 34 calls (30 tasks + 4 second steps).
        self.assertEqual(len(SEEN), 34)
        self.assertTrue(all(b["options"]["temperature"] == 0 and b["stream"] is False and len(b["tools"]) == 14 for b in SEEN))

    def test_assist_mode_offers_a_shortlist_with_examples(self):
        rc, out, _ = self.run_main("perfect", "--json", "--assist")
        rep = json.loads(out)
        self.assertEqual((rc, rep["score"]["percent"], rep["assist"]), (0, 100.0, True))
        self.assertTrue(all(len(b["tools"]) == sc.ASSIST_LIMIT for b in SEEN))
        descs = [t["function"]["description"] for b in SEEN for t in b["tools"] if t["function"]["name"] == "read_file"]
        self.assertTrue(descs and all(d.endswith(sc.EXAMPLE_NOTE + '{"path":"src/main.py"}') for d in descs))
        # The example is part of the description only; "example" is never sent as a field of the function.
        self.assertTrue(all("example" not in t["function"] for b in SEEN for t in b["tools"]))

    def test_shortlist_keeps_the_expected_tool_for_every_task(self):
        # A guard for the gateway's tool descriptions: if a rewording makes the word match drop the right tool,
        # a small model would not even see it.
        for t in DOC["tasks"]:
            offered = {x["name"] for x in sc.shortlist(DOC["tools"], t["prompt"])}
            self.assertLessEqual(len(offered), sc.ASSIST_LIMIT)
            self.assertIn("suggest_tools", offered)
            need = [t["expect"]["tool"]] + ([t["then"]["tool"]] if t["kind"] == "chain" else [])
            for name in need:
                if name:
                    self.assertIn(name, offered, t["id"])

    def test_alternative_tool_is_accepted(self):
        task = next(t for t in DOC["tasks"] if t["id"] == "select-06")
        self.assertEqual(task["expect"].get("also"), ["git_diff"])

        class Client:
            def chat(self, messages, tools):
                return {"content": "", "tool_calls": [{"function": {"name": "git_diff", "arguments": {}}}]}, 0.0

        schemas = {t["name"]: t["parameters"] for t in DOC["tools"]}
        self.assertTrue(sc.run_task(Client(), DOC, task, schemas)["pass"])
        other = next(t for t in DOC["tasks"] if t["id"] == "select-08")
        self.assertFalse(sc.run_task(Client(), DOC, other, schemas)["pass"])

    def test_text_and_string_arguments_count(self):
        rc, out, _ = self.run_main("text", "--json")
        rep = json.loads(out)
        self.assertEqual((rc, rep["score"]["percent"]), (0, 100.0))
        self.assertEqual(rep["score"]["text_calls"], 22)  # every task with a call
        rc, out, _ = self.run_main("string_args", "--json", "--only", "args")
        self.assertEqual(json.loads(out)["score"]["percent"], 100.0)

    def test_model_that_always_calls_a_tool_fails_decline_and_min_score(self):
        rc, out, _ = self.run_main("always_read", "--json", "--min-score", "80")
        rep = json.loads(out)
        self.assertEqual(rc, 1)
        self.assertEqual(rep["score"]["by_kind"]["decline"]["passed"], 0)
        # select-02 (read README.md) passes; args-01 has the wrong path.
        ok = {t["id"] for t in rep["tasks"] if t["pass"]}
        self.assertEqual(ok, {"select-02"})

    def test_bad_input_is_exit_2_and_nothing_is_sent(self):
        for extra in (["--model", "bad model;rm"], ["--ollama-url", "ftp://x"], ["--ollama-url", "http://u:p@127.0.0.1:1"],
                      ["--tasks", os.devnull], ["--timeout", "0"]):
            del SEEN[:]
            argv = ["--model", "m", "--ollama-url", self.url] + extra
            with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(sc.main(argv), 2, extra)
            self.assertEqual(SEEN, [])

    def test_redirect_is_not_followed(self):
        # SECURITY: a redirect is an error, not a second request (CWE-918).
        rc, _, err = self.run_main("redirect", "--only", "select")
        self.assertEqual(rc, 2)
        self.assertEqual(len(SEEN), 1)
        self.assertIn("HTTP 302", err)

    def test_helpers(self):
        schema = next(t["parameters"] for t in DOC["tools"] if t["name"] == "read_file")
        self.assertTrue(sc.args_valid(schema, {"path": "a"}))
        for bad in ({}, {"path": 1}, {"path": "a", "file": "b"}, {"path": "a", "length": "5"}, {"path": "a", "encoding": "hex"}, None):
            self.assertFalse(sc.args_valid(schema, bad), bad)
        self.assertTrue(sc.args_match({"path": {"eq": "src"}}, {"path": "./src/"}))
        self.assertFalse(sc.args_match({"path": {"eq": "src"}}, {"path": "../src"}))
        self.assertIsNone(sc.text_call("no call here {\"name\": \"rm\"}", {"read_file"}))
        self.assertEqual(sc.text_call("x {\"name\":\"read_file\",\"arguments\":{\"path\":\"a\"}}", {"read_file"}), ("read_file", {"path": "a"}))
        with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as f:
            json.dump({"tools": [{"name": "t", "parameters": {}}], "tasks": [{"id": "x", "kind": "select", "prompt": "p", "expect": {"tool": "other"}}]}, f)
        try:
            with self.assertRaises(sc.UsageError):
                sc.load_tasks(f.name)
        finally:
            os.unlink(f.name)


if __name__ == "__main__":
    unittest.main()
