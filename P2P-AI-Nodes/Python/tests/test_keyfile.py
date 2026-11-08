"""Identity key file rules (NODE-SPEC 2.1): owner-only creation, tightening on upgrade, refusal of unsafe files.

The POSIX tests run on Linux and macOS; the Windows tests run on Windows only (the owner's PC; GitHub Actions minutes
are used up). They mirror P2P-AI-Nodes/CPP/tests/unit.cpp so the five nodes are checked against the same cases.
"""
import os
import stat
import subprocess
import sys

import pytest

from p2pnode import keyfile
from p2pnode.keyfile import KeyFileError, load_or_create_seed, parse_seed

posix = pytest.mark.skipif(os.name == "nt", reason="POSIX permissions")
windows = pytest.mark.skipif(os.name != "nt", reason="Windows ACLs")


def test_parse_seed_is_strict():
    assert parse_seed(b"a" * 64) == b"\xaa" * 32
    assert parse_seed(b"A" * 64 + b"\r\n \t") == b"\xaa" * 32  # trailing whitespace from editors is fine
    for bad in (b"", b"a" * 62, b"a" * 66, b"not hex" + b"a" * 57, b" " + b"a" * 64, b"aa " * 21 + b"a",
                b"g" * 64, "é".encode() * 32):
        with pytest.raises(KeyFileError):
            parse_seed(bad)


@posix
def test_created_0600_and_reloaded(tmp_path):
    path = tmp_path / "node.key"
    old = os.umask(0o022)  # a typical umask must not widen the file
    try:
        a = load_or_create_seed(str(path))
    finally:
        os.umask(old)
    assert stat.S_IMODE(os.stat(path).st_mode) == 0o600
    body = path.read_bytes()
    assert len(body) == 65 and body.endswith(b"\n")  # 64 hex characters and a newline
    assert load_or_create_seed(str(path)) == a
    assert len(a) == 32


@posix
def test_tightened_when_group_readable(tmp_path, caplog):
    path = tmp_path / "node.key"
    path.write_text("a" * 64 + "\n")
    os.chmod(path, 0o644)  # an older version's file
    assert load_or_create_seed(str(path)) == b"\xaa" * 32
    assert stat.S_IMODE(os.stat(path).st_mode) == 0o600
    assert "rotate the key" in caplog.text


@posix
@pytest.mark.skipif(not hasattr(os, "geteuid") or os.geteuid() != 0, reason="needs root to chown")
def test_refused_when_unsafe_and_owned_by_another_user(tmp_path):
    path = tmp_path / "node.key"
    path.write_text("a" * 64)
    os.chmod(path, 0o644)
    os.chown(path, 65534, -1)  # nobody
    with pytest.raises(KeyFileError, match="owned by another user"):
        load_or_create_seed(str(path))
    assert stat.S_IMODE(os.stat(path).st_mode) == 0o644  # left as it was


@posix
def test_rejects_bad_files(tmp_path):
    path = tmp_path / "node.key"
    for body in ("not hex", "a" * 62, "a" * 400):
        path.write_text(body)
        os.chmod(path, 0o600)
        with pytest.raises(KeyFileError):
            load_or_create_seed(str(path))
    with pytest.raises(KeyFileError):
        load_or_create_seed(str(tmp_path))  # a directory
    # SECURITY: a dangling symlink must not make the node create its key at the link target (CWE-59).
    link, target = tmp_path / "link.key", tmp_path / "target.key"
    link.symlink_to(target)
    with pytest.raises(KeyFileError):
        load_or_create_seed(str(link))
    assert not target.exists()
    fifo = tmp_path / "fifo.key"
    os.mkfifo(fifo)
    with pytest.raises(KeyFileError, match="not a regular file"):
        load_or_create_seed(str(fifo))  # O_NONBLOCK: never blocks on a FIFO
    with pytest.raises(KeyFileError, match="cannot create"):
        load_or_create_seed(str(tmp_path / "missing-dir" / "node.key"))


def test_identity_uses_key_file(tmp_path):
    from p2pnode.crypto import Identity
    path = tmp_path / "node.key"
    path.write_text("a" * 64)
    if os.name != "nt":
        os.chmod(path, 0o600)
    assert Identity.load_or_create(str(path)).peer_id == Identity(b"\xaa" * 32).peer_id


def test_cli_exits_2_on_bad_key_file(tmp_path):
    key = tmp_path / "node.key"
    key.write_text("not hex")
    if os.name != "nt":
        os.chmod(key, 0o600)
    cfg = tmp_path / "node.json"
    cfg.write_text('{"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "gw-1", '
                   '"gateway_public_key_hex": "%s", "identity_key_file": "node.key"}' % ("0" * 64))
    r = subprocess.run([sys.executable, "-m", "p2pnode", "--config", str(cfg), "--print-capabilities"],
                       capture_output=True, text=True, cwd=os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                       timeout=60)
    assert r.returncode == 2, r.stderr
    assert "64 hex characters" in r.stderr and "not hex" not in r.stderr  # the message never echoes the content


# ---- Windows ----------------------------------------------------------------------------------------------------
def _readable_by_others(path):
    """True when the file's DACL allows Users, Everyone or Authenticated Users (or the DACL is NULL)."""
    import ctypes
    from ctypes import wintypes as w
    _, _, api, T = keyfile._win_api()
    adv = ctypes.WinDLL("advapi32", use_last_error=True)
    f = adv.GetNamedSecurityInfoW
    f.restype = w.DWORD
    f.argtypes = [w.LPCWSTR, ctypes.c_int, w.DWORD, ctypes.c_void_p, ctypes.c_void_p, ctypes.POINTER(w.LPVOID),
                  ctypes.c_void_p, ctypes.POINTER(w.LPVOID)]
    dacl, sd = w.LPVOID(), w.LPVOID()
    assert f(str(path), 1, 4, None, None, ctypes.byref(dacl), None, ctypes.byref(sd)) == 0
    try:
        if not dacl.value:
            return True
        info = T["ACL_SIZE_INFORMATION"]()
        assert api["GetAclInformation"](dacl, ctypes.byref(info), ctypes.sizeof(info), 2)
        for i in range(info.AceCount):
            ace = w.LPVOID()
            assert api["GetAce"](dacl, i, ctypes.byref(ace))
            if T["ACE_HEADER"].from_address(ace.value).AceType == 0:
                sid = ace.value + 8
                # WinBuiltinUsersSid 27, WinWorldSid 1, WinAuthenticatedUserSid 17
                if any(api["IsWellKnownSid"](sid, k) for k in (27, 1, 17)):
                    return True
        return False
    finally:
        api["LocalFree"](sd)


@windows
def test_windows_owner_only_acl(tmp_path):
    path = tmp_path / "node.key"
    a = load_or_create_seed(str(path))
    assert not _readable_by_others(path)
    assert load_or_create_seed(str(path)) == a


@windows
def test_windows_tightened_when_inherited_acl(tmp_path, caplog):
    path = tmp_path / "node.key"
    path.write_text("a" * 64 + "\n")
    # Grant Everyone (S-1-1-0) read so the test does not depend on the temp directory's inherited ACL.
    subprocess.run(["icacls", str(path), "/grant", "*S-1-1-0:R"], check=True, capture_output=True)
    assert _readable_by_others(path)
    assert load_or_create_seed(str(path)) == b"\xaa" * 32
    assert not _readable_by_others(path)
    assert "rotate the key" in caplog.text


@windows
def test_windows_rejects_bad_files(tmp_path):
    path = tmp_path / "node.key"
    with pytest.raises(KeyFileError):
        load_or_create_seed(str(tmp_path))  # a directory
    for body in ("not hex", "a" * 400):
        path.write_text(body)
        with pytest.raises(KeyFileError):
            load_or_create_seed(str(path))
    # SECURITY: a symlink at the path is refused, not followed (CWE-59). Creating one needs Developer Mode or
    # admin rights, so skip that part when the OS refuses.
    link, target = tmp_path / "link.key", tmp_path / "target.key"
    target.write_text("a" * 64)
    try:
        os.symlink(target, link)
    except OSError:
        return
    with pytest.raises(KeyFileError):
        load_or_create_seed(str(link))
