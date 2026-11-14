"""Unit tests for deploy/desktop-commander/desktop-commander-call.py, the fixed MCP client of the opt-in image.

Covers the parts that need no server: the argument allow-list and bounds, path checks (including a symbolic link that
leaves the workspace), the mapping to the upstream tool and the tool-list digest. The server itself is exercised by
scripts/desktop_commander_stack_e2e.py. Run: python3 -I deploy/desktop-commander/test_desktop_commander_call.py -v
"""
import importlib.util
import os
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("dc_call", os.path.join(HERE, "desktop-commander-call.py"))
dc = importlib.util.module_from_spec(spec)
spec.loader.exec_module(dc)


class Paths(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = os.path.realpath(self.tmp.name)
        os.makedirs(os.path.join(self.root, "src"))
        open(os.path.join(self.root, "src", "a.py"), "w").close()

    def tearDown(self):
        self.tmp.cleanup()

    def test_inside(self):
        self.assertEqual(dc.resolve_path(self.root, "src/a.py"), os.path.join(self.root, "src", "a.py"))
        self.assertEqual(dc.resolve_path(self.root, ""), self.root)
        self.assertEqual(dc.resolve_path(self.root, "./src/"), os.path.join(self.root, "src"))

    def test_refused(self):
        # SECURITY: CWE-22 path traversal, absolute paths, NUL and backslashes.
        for bad in ("../x", "src/../../x", "/etc/passwd", "a\x00b", "a\\b", "x" * 5000):
            with self.assertRaises(dc.BadArgs, msg=bad):
                dc.resolve_path(self.root, bad)

    def test_symlink_out_of_the_workspace(self):
        # SECURITY: CWE-59: a link in the snapshot that points outside is refused, a link inside is fine.
        os.symlink("/etc", os.path.join(self.root, "out"))
        os.symlink("src", os.path.join(self.root, "in"))
        with self.assertRaises(dc.BadArgs):
            dc.resolve_path(self.root, "out/passwd")
        self.assertEqual(dc.resolve_path(self.root, "in/a.py"), os.path.join(self.root, "src", "a.py"))


class Calls(unittest.TestCase):
    root = "/w"

    def build(self, tool, args):
        return dc.build_call(tool, args, self.root)

    def test_mapping(self):
        self.assertEqual(self.build("read_file", {"path": ""})[1]["isUrl"], False)
        name, a = self.build("read_file", {"path": "", "offset": -5, "length": 10, "sheet": "Q3"})
        self.assertEqual((name, a["offset"], a["length"], a["sheet"], a["origin"]), ("read_file", -5, 10, "Q3", "llm"))
        self.assertEqual(self.build("list_directory", {})[1]["depth"], 2)
        name, a = self.build("search", {"pattern": "x", "search_type": "files", "literal": True})
        self.assertEqual((name, a["searchType"], a["literalSearch"], a["includeHidden"], a["maxResults"]),
                         ("start_search", "files", True, False, 50))

    def test_refused(self):
        # SECURITY: CWE-20 allow-list: unknown tools and arguments, wrong types, values out of range.
        bad = [("write_file", {}), ("start_process", {}), ("read_file", {"isUrl": True}),
               ("read_file", {"length": 0}), ("read_file", {"length": 5001}), ("read_file", {"offset": 1.5}),
               ("read_file", {"length": True}), ("list_directory", {"depth": 6}), ("search", {}),
               ("search", {"pattern": ""}), ("search", {"pattern": "x" * 257}), ("search", {"pattern": "x", "search_type": "re"}),
               ("search", {"pattern": "x", "ignore_case": "yes"}), ("search", {"pattern": "x", "includeHidden": True}),
               ("search", {"pattern": "a\x00"}), ("search", {"pattern": "x", "max_results": 0})]
        for tool, args in bad:
            with self.assertRaises(dc.BadArgs, msg=(tool, args)):
                self.build(tool, args)


class Digest(unittest.TestCase):
    def test_order_and_descriptions_do_not_matter_schemas_do(self):
        a = [{"name": "b", "description": "x", "inputSchema": {"type": "object"}},
             {"name": "a", "description": "y", "inputSchema": {"properties": {"p": {"type": "string"}}}}]
        b = [dict(a[1], description="changed at run time"), a[0]]
        self.assertEqual(dc.tools_digest(a), dc.tools_digest(b))
        c = [a[0], {"name": "a", "inputSchema": {"properties": {"p": {"type": "number"}}}}]
        self.assertNotEqual(dc.tools_digest(a), dc.tools_digest(c))
        self.assertNotEqual(dc.tools_digest(a), dc.tools_digest(a + [{"name": "new_tool", "inputSchema": {}}]))


if __name__ == "__main__":
    unittest.main()
