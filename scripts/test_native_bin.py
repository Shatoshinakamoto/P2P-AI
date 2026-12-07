#!/usr/bin/env python3
"""Tests for scripts/native_bin.py and release_app.py's --native-bin staging (ADR-057 packaging).

Run: python3 -I scripts/test_native_bin.py
Security focus: the folder an installer ships must hold exactly the three programs and a matching SHA256SUMS;
anything else (extra file, path name, bad hash, tampered program) is refused before it is copied (NIST SI-7).
"""
from __future__ import annotations

import hashlib
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import native_bin as NB
import release_app as A


def make(folder: Path, target_os: str, tamper: str | None = None) -> Path:
    """Write a fake native-bin folder for target_os; optionally change one program after hashing it."""
    folder.mkdir(parents=True, exist_ok=True)
    lines = []
    for n in NB.file_names(target_os):
        body = f"{n}-v1".encode()
        (folder / n).write_bytes(body)
        lines.append(f"{hashlib.sha256(body).hexdigest()}  {n}\n")
    (folder / NB.SUMS).write_text("".join(lines), encoding="ascii")
    if tamper:
        (folder / tamper).write_bytes(b"tampered")
    return folder


class Verify(unittest.TestCase):
    def test_good_folders(self):
        with tempfile.TemporaryDirectory() as t:
            for os_name in NB.OSES:
                NB.verify(make(Path(t) / os_name, os_name), os_name)

    def test_refusals(self):
        with tempfile.TemporaryDirectory() as t:
            root = Path(t)
            cases = {
                "tampered": make(root / "a", "linux", tamper="p2pnode"),
                "wrong os": make(root / "b", "windows"),
                "extra file": make(root / "c", "linux"),
                "missing": make(root / "d", "linux"),
                "bad line": make(root / "e", "linux"),
                "missing dir": root / "nope",
            }
            (cases["extra file"] / "evil.sh").write_text("x")
            (cases["missing"] / "p2psandbox").unlink()
            sums = cases["bad line"] / NB.SUMS
            sums.write_text(sums.read_text().replace("  p2pnode", "  ../p2pnode"))
            for name, folder in cases.items():
                with self.subTest(name), self.assertRaises(NB.NativeBinError):
                    NB.verify(folder, "linux")

    def test_build_refuses_non_empty_out(self):
        with tempfile.TemporaryDirectory() as t:
            (Path(t) / "x").write_text("old")
            if sys.platform.startswith("linux") or sys.platform == "win32":
                with self.assertRaises(NB.NativeBinError):
                    NB.build(Path(t))


class ReleaseStaging(unittest.TestCase):
    def test_config_lists_fixed_names_only(self):
        conf = A.native_config("windows")["bundle"]["resources"]
        self.assertEqual(sorted(conf), sorted(f"native-bin/{n}" for n in NB.file_names("windows") + [NB.SUMS]))
        self.assertTrue(all(k == v for k, v in conf.items()))

    def test_stage_verifies_then_copies(self):
        with tempfile.TemporaryDirectory() as t:
            root = Path(t)
            src = make(root / "src", "linux")
            dest = root / "dest"
            dest.mkdir()
            (dest / "stale").write_text("old program")
            hashes = A.stage_native_bin(src, "linux", dest)
            self.assertEqual(sorted(hashes), sorted(NB.file_names("linux") + [NB.SUMS]))
            self.assertFalse((dest / "stale").exists())
            bad = make(root / "bad", "linux", tamper="p2p-nativebox")
            with self.assertRaises(A.ReleaseError):
                A.stage_native_bin(bad, "linux", root / "dest2")
            self.assertFalse((root / "dest2").exists())


if __name__ == "__main__":
    unittest.main()
