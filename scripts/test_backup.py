#!/usr/bin/env python3
"""Unit tests for scripts/backup.py (no Docker needed).

Exercises the parts that run in the helper container (_pack / _unpack) as plain subprocesses, the
host-side archive checks against hostile archives (absolute paths, "..", symlinks and hard links
leaving the volume, device files: CWE-22, CWE-59), backup-directory verification against tampering
(CWE-345), and argument validation (CWE-88). Run: python3 -I scripts/test_backup.py
"""
from __future__ import annotations

import contextlib
import hashlib
import importlib.util
import io
import json
import os
import subprocess
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("backup.py")
SPEC = importlib.util.spec_from_file_location("backup", SCRIPT)
if SPEC is None or SPEC.loader is None:
    raise RuntimeError("cannot load backup.py")
B = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(B)


def hostile(path: Path, name: str, kind: str = "file", link: str = "") -> None:
    """Write a .tar.gz with one crafted member."""
    with tarfile.open(path, "w:gz") as tar:
        ti = tarfile.TarInfo(name)
        if kind == "sym":
            ti.type, ti.linkname = tarfile.SYMTYPE, link
        elif kind == "hard":
            ti.type, ti.linkname = tarfile.LNKTYPE, link
        elif kind == "dev":
            ti.type = tarfile.CHRTYPE
        tar.addfile(ti, io.BytesIO(b"") if kind == "file" else None)


class PackUnpack(unittest.TestCase):
    def test_round_trip_keeps_modes_and_root(self):
        with tempfile.TemporaryDirectory() as d:
            src, dst = Path(d, "src"), Path(d, "dst")
            (src / "sub").mkdir(parents=True)
            (src / "gateway-node.key").write_bytes(b"seed")
            os.chmod(src / "gateway-node.key", 0o600)
            (src / "sub" / "state.json").write_text("{}")
            os.symlink("state.json", src / "sub" / "link")
            os.chmod(src, 0o700)
            dst.mkdir()
            archive = Path(d, "v.tar.gz")
            with open(archive, "wb") as fh:
                subprocess.run([sys.executable, "-I", str(SCRIPT), "_pack", str(src)], stdout=fh, check=True)
            self.assertEqual(B.check_members(archive), 5)  # ., key, sub, sub/state.json, sub/link
            with open(archive, "rb") as fh:
                subprocess.run([sys.executable, "-I", str(SCRIPT), "_unpack", str(dst)], stdin=fh, check=True)
            self.assertEqual((dst / "gateway-node.key").read_bytes(), b"seed")
            if os.name != "nt":   # NTFS has no POSIX modes; the helper always runs on Linux
                self.assertEqual((dst / "gateway-node.key").stat().st_mode & 0o777, 0o600)
                self.assertEqual(dst.stat().st_mode & 0o777, 0o700)   # volume root mode restored
            self.assertTrue((dst / "sub" / "link").is_symlink())
            with tarfile.open(archive) as tar:
                self.assertTrue(all(m.uname == "" and m.gname == "" for m in tar))

    def test_unpack_clear_replaces_contents(self):
        with tempfile.TemporaryDirectory() as d:
            src, dst = Path(d, "src"), Path(d, "dst")
            src.mkdir()
            (src / "new").write_text("n")
            (dst / "olddir").mkdir(parents=True)
            (dst / "old").write_text("o")
            archive = Path(d, "v.tar.gz")
            with open(archive, "wb") as fh:
                subprocess.run([sys.executable, "-I", str(SCRIPT), "_pack", str(src)], stdout=fh, check=True)
            with open(archive, "rb") as fh:
                subprocess.run([sys.executable, "-I", str(SCRIPT), "_unpack", str(dst), "--clear"], stdin=fh, check=True)
            self.assertEqual(sorted(os.listdir(dst)), ["new"])


class HostileArchives(unittest.TestCase):
    CASES = [
        ("/etc/passwd", "file", ""),
        ("../escape", "file", ""),
        ("a/../../escape", "file", ""),
        ("C:/windows/x", "file", ""),
        ("link", "sym", "/etc/shadow"),
        ("sub/link", "sym", "../../outside"),
        ("hard", "hard", "../outside"),
        ("dev", "dev", ""),
    ]

    def test_check_members_rejects(self):
        with tempfile.TemporaryDirectory() as d:
            for name, kind, link in self.CASES:
                p = Path(d, "x.tar.gz")
                hostile(p, name, kind, link)
                with self.assertRaises(B.BackupError, msg=f"{name} {kind} {link}"):
                    B.check_members(p)

    def test_helper_unpack_refuses_escape_even_without_host_check(self):
        with tempfile.TemporaryDirectory() as d:
            dst = Path(d, "dst")
            dst.mkdir()
            p = Path(d, "x.tar.gz")
            hostile(p, "../escape")
            with open(p, "rb") as fh:
                res = subprocess.run([sys.executable, "-I", str(SCRIPT), "_unpack", str(dst)],
                                     stdin=fh, capture_output=True)
            self.assertNotEqual(res.returncode, 0)
            self.assertFalse(Path(d, "escape").exists())


class BackupDirectory(unittest.TestCase):
    def make(self, d: str) -> Path:
        src = Path(d, "data")
        src.mkdir()
        (src / "f").write_text("x")
        dest = Path(d, "p2p-ai-20261108T000000Z")
        dest.mkdir()
        archive = dest / "gateway_data.tar.gz"
        with open(archive, "wb") as fh:
            subprocess.run([sys.executable, "-I", str(SCRIPT), "_pack", str(src)], stdout=fh, check=True)
        digest = hashlib.sha256(archive.read_bytes()).hexdigest()
        manifest = {"format": "p2p-ai-volume-backup/1", "project": "p2p-ai", "created": "20261108T000000Z",
                    "volumes": {"gateway_data": {"file": "gateway_data.tar.gz", "sha256": digest,
                                                 "members": B.check_members(archive)}}}
        (dest / "manifest.json").write_text(json.dumps(manifest))
        (dest / "SHA256SUMS").write_text(f"{digest}  gateway_data.tar.gz\n")
        return dest

    def quiet(self, fn, *args):
        with contextlib.redirect_stdout(io.StringIO()):
            return fn(*args)

    def test_valid_backup_verifies(self):
        with tempfile.TemporaryDirectory() as d:
            dest = self.make(d)
            _, manifest = self.quiet(B.load_backup, str(dest))
            self.assertEqual(manifest["project"], "p2p-ai")

    def test_tampered_archive_fails(self):
        with tempfile.TemporaryDirectory() as d:
            dest = self.make(d)
            with open(dest / "gateway_data.tar.gz", "ab") as fh:
                fh.write(b"x")
            with self.assertRaises(B.BackupError):
                self.quiet(B.load_backup, str(dest))

    def test_manifest_path_injection_fails(self):
        with tempfile.TemporaryDirectory() as d:
            dest = self.make(d)
            m = json.loads((dest / "manifest.json").read_text())
            m["volumes"]["gateway_data"]["file"] = "../../etc/passwd"
            (dest / "manifest.json").write_text(json.dumps(m))
            with self.assertRaises(B.BackupError):
                self.quiet(B.load_backup, str(dest))

    def test_bad_directory_name_fails(self):
        with tempfile.TemporaryDirectory() as d:
            with self.assertRaises(B.BackupError):
                B.load_backup(d)


class Arguments(unittest.TestCase):
    def test_invalid_project_and_volume_names(self):
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(B.main(["list", "-p", "Bad;Name"]), 2)
            self.assertEqual(B.main(["backup", "-p", "p2p-ai", "--out", ".", "--volumes", "a b"]), 2)
            with self.assertRaises(SystemExit):     # argparse: "--rm" is not a project name
                B.main(["backup", "-p", "--rm", "--out", "."])

    def test_helper_command_is_locked_down(self):
        cmd = B.helper_cmd("p2p-ai_gateway_data", "/src", True, ["DAC_READ_SEARCH"], False, ["_pack", "/src"])
        for flag in ("--read-only", "--cap-drop", "no-new-privileges"):
            self.assertIn(flag, cmd)
        self.assertEqual(cmd[cmd.index("--network") + 1], "none")
        self.assertIn("type=volume,source=p2p-ai_gateway_data,target=/src,readonly", cmd)
        self.assertEqual([cmd[i + 1] for i, c in enumerate(cmd) if c == "--cap-add"], ["DAC_READ_SEARCH"])
        self.assertIn("@sha256:", B.HELPER_IMAGE)


if __name__ == "__main__":
    unittest.main()
