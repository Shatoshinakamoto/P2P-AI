"""Tests for the packaged manager's entry point (packaging/windows/entry_manager.py, shared by all three builds).

Covers the macOS start from Finder: no arguments (or only Finder's ``-psn_`` serial number) gives the per-user
defaults; any other argument list is passed on unchanged, so a launch entry's own options are never replaced.
"""
import importlib.util
import os
import sys
import types
import unittest
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
ENTRY = os.path.join(HERE, "..", "packaging", "windows", "entry_manager.py")


def _load():
    # The entry imports p2pmanager.__main__.main; a stand-in keeps this test independent of the manager.
    stub = types.ModuleType("p2pmanager.__main__")
    stub.main = lambda argv=None: 0
    with mock.patch.dict(sys.modules, {"p2pmanager.__main__": stub}):
        spec = importlib.util.spec_from_file_location("entry_manager_under_test", ENTRY)
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
    return mod


class MacosDefaults(unittest.TestCase):
    def setUp(self):
        self.m = _load()
        self.home = "/Users/alex"
        self.default = ["--config", "/Users/alex/Library/Application Support/P2P-AI-Node/node.json", "--tray"]

    def test_no_arguments_give_the_defaults(self):
        self.assertEqual(self.m.macos_default_args([], self.home), self.default)

    def test_defaults_are_posix_paths_on_any_host(self):
        # The shared entry is also imported on Windows, where os.path is ntpath: the macOS default must keep "/"
        # (found by the PC batch rd38 to rd44, 2026-11-14).
        import ntpath
        with mock.patch.object(os, "path", ntpath):
            self.assertEqual(self.m.macos_default_args([], self.home), self.default)

    def test_finder_serial_number_is_dropped(self):
        self.assertEqual(self.m.macos_default_args(["-psn_0_123456"], self.home), self.default)

    def test_explicit_arguments_stay(self):
        argv = ["--config", "/tmp/x/node.json", "--tray", "--start-node", "--no-browser"]
        self.assertEqual(self.m.macos_default_args(argv, self.home), argv)

    def test_only_the_exact_psn_form_is_dropped(self):
        # SECURITY: an argument that merely starts with -psn_ is not silently ignored.
        self.assertEqual(self.m.macos_default_args(["-psn_x"], self.home), ["-psn_x"])
        self.assertEqual(self.m.macos_default_args(["--version", "-psn_0_1"], self.home), ["--version"])

    @unittest.skipIf(os.name == "nt", "POSIX file modes; the macOS data folder is never made on Windows")
    def test_private_dir_is_owner_only(self):
        import tempfile
        with tempfile.TemporaryDirectory() as t:
            p = os.path.join(t, "a", "b")
            self.m._ensure_private_dir(p)
            self.assertEqual(os.stat(p).st_mode & 0o777, 0o700)
            os.chmod(p, 0o755)
            self.m._ensure_private_dir(p)
            self.assertEqual(os.stat(p).st_mode & 0o777, 0o700)


if __name__ == "__main__":
    unittest.main()
