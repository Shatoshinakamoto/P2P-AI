#!/usr/bin/env python3
"""Tests for scripts/check_api_docs.py (the developer API docs coverage check). Standard library only.

Covers: path normalisation, the hand-written regex expander (alternation, optional groups, the form cap), template
matching for source patterns and doc placeholders, the source scan (literals, regexes, dispatcher sub-routes, the
Next.js file layout with methods, Rust test modules, client-only routes), coverage pass and fail, refusal of files
outside the root (CWE-22, CWE-59), and the command-line exit codes (0, 1, 2).
Each test builds a small fake repository in a temporary folder, so the real tree is never scanned or changed.
Run: python3 -I scripts/test_check_api_docs.py
"""
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "check_api_docs.py"

# Load the script as a module from its absolute path (scripts/ is not a package).
_spec = importlib.util.spec_from_file_location("check_api_docs", SCRIPT)
cad = importlib.util.module_from_spec(_spec)
sys.modules["check_api_docs"] = cad  # dataclasses look the module up by name
_spec.loader.exec_module(cad)


class PureFunctionsTest(unittest.TestCase):
    def test_normalise(self):
        self.assertEqual(cad.normalise("/v1/projects/{id}/files/"), "/v1/projects/{}/files")
        self.assertEqual(cad.normalise("/api/logs?after=N"), "/api/logs")
        self.assertEqual(cad.normalise("/v1/models[?all=1]"), "/v1/models")
        self.assertEqual(cad.normalise("/v1/x#anchor"), "/v1/x")
        self.assertEqual(cad.normalise("/v1/p/prj-{hex}"), "/v1/p/{}")
        self.assertEqual(cad.normalise("/"), "/")

    def test_expand_regex_alternation_and_optional(self):
        got = cad.expand_regex(r"^/v1/missions/([a-z0-9-]+)/(pause|resume|stop)$")
        self.assertEqual(got, ["/v1/missions/{}/pause", "/v1/missions/{}/resume", "/v1/missions/{}/stop"])
        got = cad.expand_regex(r"^/v1/runs/([^/]+)(?:/events)?$")
        self.assertEqual(got, ["/v1/runs/{}", "/v1/runs/{}/events"])
        self.assertEqual(cad.expand_regex(r"^/v1/files/(?P<id>\w+)$"), ["/v1/files/{}"])

    def test_expand_regex_is_capped(self):
        # Eight independent two-way groups would give 256 forms; the expander stops at MAX_FORMS.
        rx = "^/v1" + "(/a|/b)" * 8 + "$"
        self.assertLessEqual(len(cad.expand_regex(rx)), cad.MAX_FORMS)

    def test_template_matches(self):
        self.assertTrue(cad.template_matches("/v1/projects/{}", "/v1/projects/{}/files"))
        self.assertFalse(cad.template_matches("/v1/projects/{}", "/v1/projects/{}/files", multi=False))
        self.assertTrue(cad.template_matches("/v1/admin/keys/{}/data", "/v1/admin/keys/admin-root/data", multi=False))
        self.assertFalse(cad.template_matches("/v1/a/{}", "/v1/b/x"))

    def test_strip_rust_tests(self):
        text = 'route("/v1/real")\n#[cfg(test)]\nmod t { get("/v1/test-only") }\n'
        self.assertNotIn("/v1/test-only", cad.strip_rust_tests(text))
        self.assertIn("/v1/real", cad.strip_rust_tests(text))


class FakeRepoTest(unittest.TestCase):
    """Scan a fake repository with services defined by the test."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name).resolve()

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, rel, text):
        p = self.root / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text, encoding="utf-8")

    def svc(self, **kw):
        base = dict(name="demo", title="Demo", docs=["docs/api/demo.md"], sources=["src/*.go", "src/*.rs"],
                    exclude=["*_test.go"])
        base.update(kw)
        return cad.Service(**base)

    def paths(self, svc):
        return {r.path: r.kind for r in cad.scan_service(self.root, svc)}

    def test_scan_finds_literals_regexes_and_sub_routes(self):
        self.write("src/main.go", 'mux.HandleFunc("/v1/things", h)\n'
                                  'var re = regexp.MustCompile(`^/v1/things/([a-z]+)/(start|stop)$`)\n'
                                  'if sub == "/files" { }\n'
                                  'os.Open("/tmp/not-a-route")\n'
                                  'client.Get("/v1/adverts")\n')
        self.write("src/main_test.go", 'get("/v1/only-in-tests")\n')
        self.write("src/lib.rs", 'route("/api/rust")\n#[cfg(test)]\nmod t { get("/api/rust-test") }\n')
        svc = self.svc(sub_rules=[cad.SubRule("src/main.go", r'sub == "(/[a-z/]+)"', "/v1/things/{}")],
                       client_only=["/v1/adverts"])
        got = self.paths(svc)
        self.assertEqual(got.get("/v1/things"), "literal")
        self.assertEqual(got.get("/v1/things/{}/start"), "regex")
        self.assertEqual(got.get("/v1/things/{}/stop"), "regex")
        self.assertEqual(got.get("/v1/things/{}/files"), "sub")
        self.assertEqual(got.get("/api/rust"), "literal")
        for absent in ("/tmp/not-a-route", "/v1/adverts", "/v1/only-in-tests", "/api/rust-test"):
            self.assertNotIn(absent, got)

    def test_not_served_forms_are_dropped(self):
        self.write("src/main.go", 'regexp.MustCompile(`^/v1/p/([a-z]+)/(open|close)$`)\n')
        svc = self.svc(not_served=["/v1/p/{}/close"])
        self.assertEqual(sorted(self.paths(svc)), ["/v1/p/{}/open"])

    def test_nextjs_routes_need_each_method(self):
        api = "web/src/app/api"
        self.write(f"{api}/items/route.ts", "export async function GET() {}\nexport const POST = h;\n")
        self.write(f"{api}/items/[id]/route.ts", "export function DELETE() {}\n")
        svc = self.svc(sources=[], nextjs_api_dir=api)
        got = sorted((r.method, r.path) for r in cad.scan_service(self.root, svc))
        self.assertEqual(got, [("DELETE", "/api/items/{}"), ("GET", "/api/items"), ("POST", "/api/items")])
        # The doc names GET and DELETE but not POST: exactly one route is missing.
        self.write("docs/api/demo.md", "| `GET` | `/api/items` | list |\n| `DELETE` | `/api/items/{id}` | delete |\n")
        rep = cad.check(self.root, [], services=[svc])
        missing = [(e["method"], e["path"]) for s in rep["services"] for e in s["routes"] if not e["documented"]]
        self.assertEqual(missing, [("POST", "/api/items")])

    def test_coverage_pass_and_fail(self):
        self.write("src/main.go", 'mux.Handle("/v1/projects/", h)\nmux.Handle("/v1/secret-new", h)\n'
                                  'regexp.MustCompile(`^/v1/runs/([^/]+)/events$`)\n')
        # Paths count only inside code spans: the plain-text mention of /v1/secret-new does not cover it.
        self.write("docs/api/demo.md", "| `GET` | `/v1/projects/{id}` | one |\n"
                                       "| `GET` | `/v1/runs/{run_id}/events` | log |\n"
                                       "Plain text /v1/secret-new is not a code span.\n")
        rep = cad.check(self.root, [], services=[self.svc()])
        self.assertEqual(rep["routes"], 3)
        self.assertEqual(rep["missing"], 1)
        miss = [e["path"] for e in rep["services"][0]["routes"] if not e["documented"]]
        self.assertEqual(miss, ["/v1/secret-new"])
        self.write("docs/api/demo.md", "`/v1/projects/{id}` `/v1/runs/{id}/events` `/v1/secret-new`\n")
        self.assertEqual(cad.check(self.root, [], services=[self.svc()])["missing"], 0)

    def test_missing_doc_page_is_an_error(self):
        self.write("src/main.go", 'mux.Handle("/v1/x", h)\n')
        with self.assertRaises(cad.CheckError):
            cad.check(self.root, [], services=[self.svc()])

    def test_symlink_outside_root_is_refused(self):
        outside = tempfile.TemporaryDirectory()
        self.addCleanup(outside.cleanup)
        target = Path(outside.name) / "evil.go"
        target.write_text('mux.Handle("/v1/evil", h)\n', encoding="utf-8")
        (self.root / "src").mkdir()
        try:
            os.symlink(target, self.root / "src" / "link.go")
        except OSError:
            self.skipTest("symlinks not available")
        self.write("docs/api/demo.md", "`/v1/evil`\n")
        with self.assertRaises(cad.CheckError) as ctx:
            cad.check(self.root, [], services=[self.svc()])
        self.assertIn("outside the repository", str(ctx.exception))

    def test_oversized_file_is_refused(self):
        self.write("src/big.go", "x" * 16)
        old = cad.MAX_FILE_BYTES
        cad.MAX_FILE_BYTES = 8
        try:
            with self.assertRaises(cad.CheckError):
                cad.read_text(self.root, Path("src/big.go"))
        finally:
            cad.MAX_FILE_BYTES = old


class CliTest(unittest.TestCase):
    """Exit codes of the real command line, run against an empty fake root."""

    def run_cli(self, *args):
        with tempfile.TemporaryDirectory() as d:
            p = subprocess.run([sys.executable, "-I", str(SCRIPT), "--root", d, *args], capture_output=True, text=True)
        return p.returncode, p.stdout + p.stderr

    def test_unknown_service_exits_2(self):
        rc, out = self.run_cli("--service", "no-such-service")
        self.assertEqual(rc, 2, out)
        self.assertIn("unknown service", out)

    def test_missing_pages_exit_2(self):
        rc, out = self.run_cli("--service", "deploy-services")
        self.assertEqual(rc, 2, out)
        self.assertIn("API page missing", out)

    def test_real_repository_is_fully_documented(self):
        # The real tree: every recognised route must be documented (this is the gate itself).
        p = subprocess.run([sys.executable, "-I", str(SCRIPT), "--json"], capture_output=True, text=True)
        self.assertEqual(p.returncode, 0, p.stdout[-2000:] + p.stderr)
        rep = json.loads(p.stdout)
        self.assertEqual(rep["missing"], 0)
        self.assertGreater(rep["routes"], 100)


if __name__ == "__main__":
    unittest.main(verbosity=2)
