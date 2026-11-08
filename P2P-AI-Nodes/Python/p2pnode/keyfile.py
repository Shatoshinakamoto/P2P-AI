"""Identity key file: load or create the node's Ed25519 seed, owner-only (NODE-SPEC section 2.1).

Purpose: the seed in ``identity_key_file`` is the node's signing secret (its peer id). This module is the only code
that reads or writes it, so that the Python node handles the file exactly like the Go, Rust, TypeScript and C++ nodes.

Inputs / trust boundaries: a path from the operator's config, and whatever is at that path on disk. Another local
account, or an older version of the node, may have created or changed the file, so its type, size, content and
permissions are all checked. Output: the 32-byte seed.

Security controls:
- Create: POSIX ``O_CREAT|O_EXCL|O_NOFOLLOW`` with mode 0600; Windows ``CreateFileW(CREATE_NEW)`` with a protected
  owner-only DACL ``D:P(A;;FA;;;<user SID>)(A;;FA;;;SY)`` applied atomically at creation. Nothing already at the path,
  including a planted or dangling link, is opened or followed (CWE-59, CWE-367, CWE-732; NIST SP 800-57).
- Load: one handle for the checks and the read (CWE-367); regular files only; Windows refuses reparse points
  (``FILE_FLAG_OPEN_REPARSE_POINT``); at most 256 bytes; exactly 64 hex characters (CWE-20).
- Permissions: an unsafe file this account owns is tightened with a warning, one owned by anyone else is refused
  (deny by default; CWE-732, CWE-522; NIST SP 800-53 AC-6).
- The seed comes from ``os.urandom`` (the OS CSPRNG, CWE-330). The file is fsynced before the key is used.
- Python can't reliably wipe memory: ``bytes`` objects are immutable and may be copied. Mutable buffers are zeroed
  where we hold them; the rest is an accepted limitation (see docs/features/node-key-file.md).

Dependencies: standard library only (``os``, ``stat``, ``ctypes`` on Windows), so the checks have no third-party code
in the path of the secret.
"""
import logging
import os
import stat

log = logging.getLogger("p2pnode")

#: Largest key file accepted (64 hex characters plus generous room for whitespace).
MAX_BYTES = 256
_HEX = frozenset(b"0123456789abcdefABCDEF")


class KeyFileError(ValueError):
    """The identity key file is unsafe, malformed or can't be read or written. The message never holds the seed."""


def _wipe(buf):
    """Zero a mutable buffer in place (best effort; see the module header)."""
    for i in range(len(buf)):
        buf[i] = 0


def parse_seed(data):
    """Return the 32-byte seed from the file's bytes.

    :param data: the raw file content (``bytes`` or ``bytearray``), at most ``MAX_BYTES``.
    :returns: the seed as ``bytes``.
    :raises KeyFileError: unless the content is exactly 64 hex characters, optionally followed by whitespace.
    """
    text = bytes(data).rstrip(b" \t\r\n\v\f")
    # SECURITY: strict allow-list; bytes.fromhex alone would also accept spaces between the pairs (CWE-20).
    if len(text) != 64 or not all(c in _HEX for c in text):
        raise KeyFileError("identity key file must hold 64 hex characters")
    return bytes.fromhex(text.decode("ascii"))


def load_or_create_seed(path):
    """Load the seed from ``path``, or create a new owner-only key file there when nothing is at the path.

    :param path: the configured ``identity_key_file``.
    :returns: the 32-byte seed.
    :raises KeyFileError: on an unsafe, malformed or unreadable file (the node then stops at start).
    """
    if os.name == "nt":
        return _win_load_or_create(path)
    return _posix_load_or_create(path)


# ---------------------------------------------------------------------------------------------------------------
# POSIX
# ---------------------------------------------------------------------------------------------------------------
def _posix_load_or_create(path):
    try:
        # SECURITY: open first and check the opened file with fstat, so the checked file is the read file (CWE-367).
        # O_NONBLOCK keeps a FIFO at the path from blocking before the regular-file check.
        fd = os.open(path, os.O_RDONLY | os.O_CLOEXEC | os.O_NONBLOCK)
    except FileNotFoundError:
        return _posix_create(path)
    except OSError as e:
        raise KeyFileError("cannot open identity key file") from e
    buf = bytearray()
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode):
            raise KeyFileError("identity key file is not a regular file")
        if st.st_mode & 0o077:
            # Older versions created the file with the process umask (often 0644). Tighten a file this user owns,
            # so upgrades keep working, and say so; refuse one owned by someone else (deny by default).
            if st.st_uid != os.geteuid():
                raise KeyFileError("identity key file is accessible by group or others and owned by another user "
                                   "(chmod 600 it)")
            try:
                os.fchmod(fd, 0o600)
            except OSError as e:
                raise KeyFileError("cannot restrict identity key file permissions (chmod 600 it)") from e
            log.warning("identity key file %s was accessible by group or others; permissions set to 0600. If other "
                        "users could read it, rotate the key (this changes the node's peer id).", path)
        if st.st_size > MAX_BYTES:
            raise KeyFileError("identity key file too large")
        while len(buf) <= MAX_BYTES:
            chunk = os.read(fd, MAX_BYTES + 1 - len(buf))
            if not chunk:
                break
            buf += chunk
        if len(buf) > MAX_BYTES:
            raise KeyFileError("identity key file too large")
        return parse_seed(buf)
    finally:
        _wipe(buf)
        os.close(fd)


def _posix_create(path):
    seed = os.urandom(32)
    text = bytearray(seed.hex().encode("ascii") + b"\n")
    try:
        # SECURITY: O_EXCL never opens or overwrites anything at the path and O_NOFOLLOW refuses a symlink, even a
        # dangling one; mode 0600 is applied atomically at creation (the umask can only remove bits).
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_CLOEXEC | os.O_NOFOLLOW, 0o600)
    except OSError as e:
        _wipe(text)
        raise KeyFileError("cannot create identity key file") from e
    try:
        view = memoryview(text)
        while view:
            n = os.write(fd, view)
            view = view[n:]
        os.fsync(fd)  # durable before use: a crash right after the first start must not lose the identity
    except OSError as e:
        os.close(fd)
        fd = -1
        try:
            os.unlink(path)
        except OSError:
            pass
        raise KeyFileError("cannot write identity key file") from e
    finally:
        _wipe(text)
        if fd >= 0:
            os.close(fd)
    return seed


# ---------------------------------------------------------------------------------------------------------------
# Windows (ctypes; same calls and rules as P2P-AI-Nodes/CPP/src/crypto.cpp)
# ---------------------------------------------------------------------------------------------------------------
_GENERIC_READ, _GENERIC_WRITE = 0x80000000, 0x40000000
_READ_CONTROL, _WRITE_DAC = 0x00020000, 0x00040000
_FILE_SHARE_READ = 0x1
_CREATE_NEW, _OPEN_EXISTING = 1, 3
_FILE_ATTRIBUTE_NORMAL, _FILE_ATTRIBUTE_DIRECTORY, _FILE_ATTRIBUTE_REPARSE_POINT = 0x80, 0x10, 0x400
_FILE_FLAG_OPEN_REPARSE_POINT, _FILE_FLAG_WRITE_THROUGH = 0x00200000, 0x80000000
_FILE_TYPE_DISK = 1
_ERROR_FILE_NOT_FOUND, _ERROR_ACCESS_DENIED = 2, 5
_SE_FILE_OBJECT = 1
_OWNER_SECURITY_INFORMATION, _DACL_SECURITY_INFORMATION = 0x1, 0x4
_PROTECTED_DACL_SECURITY_INFORMATION = 0x80000000
_TOKEN_QUERY, _TOKEN_USER_CLASS = 0x8, 1
_ACCESS_ALLOWED_ACE_TYPE, _ACCESS_DENIED_ACE_TYPE = 0, 1
_WIN_LOCAL_SYSTEM_SID, _WIN_BUILTIN_ADMINISTRATORS_SID = 22, 26
_ACL_SIZE_INFORMATION_CLASS = 2
_SDDL_REVISION_1 = 1


def _win_api():
    """Load kernel32/advapi32 with typed signatures (lazily, so importing this module works on every OS)."""
    import ctypes
    from ctypes import wintypes as w

    class FILETIME(ctypes.Structure):
        _fields_ = [("lo", w.DWORD), ("hi", w.DWORD)]

    class BY_HANDLE_FILE_INFORMATION(ctypes.Structure):
        _fields_ = [("dwFileAttributes", w.DWORD), ("ftCreationTime", FILETIME), ("ftLastAccessTime", FILETIME),
                    ("ftLastWriteTime", FILETIME), ("dwVolumeSerialNumber", w.DWORD), ("nFileSizeHigh", w.DWORD),
                    ("nFileSizeLow", w.DWORD), ("nNumberOfLinks", w.DWORD), ("nFileIndexHigh", w.DWORD),
                    ("nFileIndexLow", w.DWORD)]

    class SECURITY_ATTRIBUTES(ctypes.Structure):
        _fields_ = [("nLength", w.DWORD), ("lpSecurityDescriptor", w.LPVOID), ("bInheritHandle", w.BOOL)]

    class ACL_SIZE_INFORMATION(ctypes.Structure):
        _fields_ = [("AceCount", w.DWORD), ("AclBytesInUse", w.DWORD), ("AclBytesFree", w.DWORD)]

    class ACE_HEADER(ctypes.Structure):
        _fields_ = [("AceType", w.BYTE), ("AceFlags", w.BYTE), ("AceSize", w.WORD)]

    class SID_AND_ATTRIBUTES(ctypes.Structure):
        _fields_ = [("Sid", w.LPVOID), ("Attributes", w.DWORD)]

    k32 = ctypes.WinDLL("kernel32", use_last_error=True)
    adv = ctypes.WinDLL("advapi32", use_last_error=True)

    def fn(dll, name, res, *args):
        f = getattr(dll, name)
        f.restype, f.argtypes = res, list(args)
        return f

    P = ctypes.POINTER
    api = {
        "CreateFileW": fn(k32, "CreateFileW", w.HANDLE, w.LPCWSTR, w.DWORD, w.DWORD, P(SECURITY_ATTRIBUTES), w.DWORD,
                          w.DWORD, w.HANDLE),
        "CloseHandle": fn(k32, "CloseHandle", w.BOOL, w.HANDLE),
        "GetFileType": fn(k32, "GetFileType", w.DWORD, w.HANDLE),
        "GetFileInformationByHandle": fn(k32, "GetFileInformationByHandle", w.BOOL, w.HANDLE,
                                         P(BY_HANDLE_FILE_INFORMATION)),
        "ReadFile": fn(k32, "ReadFile", w.BOOL, w.HANDLE, w.LPVOID, w.DWORD, P(w.DWORD), w.LPVOID),
        "WriteFile": fn(k32, "WriteFile", w.BOOL, w.HANDLE, w.LPCVOID, w.DWORD, P(w.DWORD), w.LPVOID),
        "FlushFileBuffers": fn(k32, "FlushFileBuffers", w.BOOL, w.HANDLE),
        "DeleteFileW": fn(k32, "DeleteFileW", w.BOOL, w.LPCWSTR),
        "LocalFree": fn(k32, "LocalFree", w.HLOCAL, w.HLOCAL),
        "GetCurrentProcess": fn(k32, "GetCurrentProcess", w.HANDLE),
        "OpenProcessToken": fn(adv, "OpenProcessToken", w.BOOL, w.HANDLE, w.DWORD, P(w.HANDLE)),
        "GetTokenInformation": fn(adv, "GetTokenInformation", w.BOOL, w.HANDLE, ctypes.c_int, w.LPVOID, w.DWORD,
                                  P(w.DWORD)),
        "ConvertSidToStringSidW": fn(adv, "ConvertSidToStringSidW", w.BOOL, w.LPVOID, P(w.LPWSTR)),
        "ConvertStringSecurityDescriptorToSecurityDescriptorW": fn(
            adv, "ConvertStringSecurityDescriptorToSecurityDescriptorW", w.BOOL, w.LPCWSTR, w.DWORD, P(w.LPVOID),
            P(w.ULONG)),
        "GetSecurityInfo": fn(adv, "GetSecurityInfo", w.DWORD, w.HANDLE, ctypes.c_int, w.DWORD, P(w.LPVOID),
                              P(w.LPVOID), P(w.LPVOID), P(w.LPVOID), P(w.LPVOID)),
        "SetSecurityInfo": fn(adv, "SetSecurityInfo", w.DWORD, w.HANDLE, ctypes.c_int, w.DWORD, w.LPVOID, w.LPVOID,
                              w.LPVOID, w.LPVOID),
        "GetSecurityDescriptorDacl": fn(adv, "GetSecurityDescriptorDacl", w.BOOL, w.LPVOID, P(w.BOOL), P(w.LPVOID),
                                        P(w.BOOL)),
        "GetAclInformation": fn(adv, "GetAclInformation", w.BOOL, w.LPVOID, w.LPVOID, w.DWORD, ctypes.c_int),
        "GetAce": fn(adv, "GetAce", w.BOOL, w.LPVOID, w.DWORD, P(w.LPVOID)),
        "EqualSid": fn(adv, "EqualSid", w.BOOL, w.LPVOID, w.LPVOID),
        "IsWellKnownSid": fn(adv, "IsWellKnownSid", w.BOOL, w.LPVOID, ctypes.c_int),
    }
    types = {"BY_HANDLE_FILE_INFORMATION": BY_HANDLE_FILE_INFORMATION, "SECURITY_ATTRIBUTES": SECURITY_ATTRIBUTES,
             "ACL_SIZE_INFORMATION": ACL_SIZE_INFORMATION, "ACE_HEADER": ACE_HEADER,
             "SID_AND_ATTRIBUTES": SID_AND_ATTRIBUTES}
    return ctypes, w, api, types


def _win_load_or_create(path):
    ctypes, w, api, T = _win_api()
    invalid = w.HANDLE(-1).value

    def last_error():
        return ctypes.get_last_error()

    # The SID of the account this process runs as (token user), copied into a buffer we own.
    tok = w.HANDLE()
    if not api["OpenProcessToken"](api["GetCurrentProcess"](), _TOKEN_QUERY, ctypes.byref(tok)):
        raise KeyFileError("cannot open process token")
    try:
        need = w.DWORD(0)
        api["GetTokenInformation"](tok, _TOKEN_USER_CLASS, None, 0, ctypes.byref(need))
        tu = ctypes.create_string_buffer(max(need.value, 1))
        if not api["GetTokenInformation"](tok, _TOKEN_USER_CLASS, tu, need, ctypes.byref(need)):
            raise KeyFileError("cannot read process token user")
    finally:
        api["CloseHandle"](tok)
    user_sid = T["SID_AND_ATTRIBUTES"].from_buffer(tu).Sid  # points into tu, which stays alive below

    def is_us(sid):
        return bool(api["EqualSid"](sid, user_sid))

    def well_known(sid, kind):
        return bool(api["IsWellKnownSid"](sid, kind))

    def owner_only_sd():
        """Build D:P(A;;FA;;;<user>)(A;;FA;;;SY). The SID string comes from the token, not from input (CWE-74)."""
        s = w.LPWSTR()
        if not api["ConvertSidToStringSidW"](user_sid, ctypes.byref(s)):
            raise KeyFileError("cannot format user SID")
        try:
            sddl = "D:P(A;;FA;;;%s)(A;;FA;;;SY)" % s.value
        finally:
            api["LocalFree"](ctypes.cast(s, w.HLOCAL))
        sd = w.LPVOID()
        if not api["ConvertStringSecurityDescriptorToSecurityDescriptorW"](sddl, _SDDL_REVISION_1, ctypes.byref(sd),
                                                                           None):
            raise KeyFileError("cannot build owner-only security descriptor")
        return sd  # caller frees with LocalFree

    def dacl_is_owner_only(dacl):
        """Every allow ACE names this user, SYSTEM or Administrators; deny ACEs are fine; NULL or other types fail."""
        if not dacl:
            return False  # NULL DACL: everyone has full access
        info = T["ACL_SIZE_INFORMATION"]()
        if not api["GetAclInformation"](dacl, ctypes.byref(info), ctypes.sizeof(info), _ACL_SIZE_INFORMATION_CLASS):
            return False
        for i in range(info.AceCount):
            ace = w.LPVOID()
            if not api["GetAce"](dacl, i, ctypes.byref(ace)):
                return False
            kind = T["ACE_HEADER"].from_address(ace.value).AceType
            if kind == _ACCESS_DENIED_ACE_TYPE:
                continue
            if kind != _ACCESS_ALLOWED_ACE_TYPE:
                return False  # object, callback or conditional ACEs: refuse
            sid = ace.value + 8  # ACCESS_ALLOWED_ACE: header (4) + mask (4), then the SID
            if is_us(sid) or well_known(sid, _WIN_LOCAL_SYSTEM_SID) or well_known(sid, _WIN_BUILTIN_ADMINISTRATORS_SID):
                continue
            return False
        return True

    # Load: open the path itself, never what a reparse point (symlink/junction) points at (CWE-59), and check the
    # opened handle (CWE-367). WRITE_DAC lets us tighten an unsafe ACL; without it fall back to a read-only check.
    flags = _FILE_ATTRIBUTE_NORMAL | _FILE_FLAG_OPEN_REPARSE_POINT
    h = api["CreateFileW"](path, _GENERIC_READ | _READ_CONTROL | _WRITE_DAC, _FILE_SHARE_READ, None, _OPEN_EXISTING,
                           flags, None)
    if h == invalid and last_error() == _ERROR_ACCESS_DENIED:
        h = api["CreateFileW"](path, _GENERIC_READ | _READ_CONTROL, _FILE_SHARE_READ, None, _OPEN_EXISTING, flags, None)
    open_err = last_error() if h == invalid else 0
    if h != invalid:
        buf = None
        try:
            fi = T["BY_HANDLE_FILE_INFORMATION"]()
            if (api["GetFileType"](h) != _FILE_TYPE_DISK or not api["GetFileInformationByHandle"](h, ctypes.byref(fi))
                    or fi.dwFileAttributes & (_FILE_ATTRIBUTE_REPARSE_POINT | _FILE_ATTRIBUTE_DIRECTORY)):
                raise KeyFileError("identity key file is not a regular file")
            if fi.nFileSizeHigh or fi.nFileSizeLow > MAX_BYTES:
                raise KeyFileError("identity key file too large")
            owner, dacl, sdp = w.LPVOID(), w.LPVOID(), w.LPVOID()
            if api["GetSecurityInfo"](h, _SE_FILE_OBJECT, _OWNER_SECURITY_INFORMATION | _DACL_SECURITY_INFORMATION,
                                      ctypes.byref(owner), None, ctypes.byref(dacl), None, ctypes.byref(sdp)) != 0:
                raise KeyFileError("cannot read identity key file permissions")
            try:
                if not dacl_is_owner_only(dacl.value):
                    # Older versions created the file with inherited ACLs (often readable by Users). Tighten a file
                    # this user (or Administrators, for an elevated process) owns; refuse any other owner.
                    if not owner.value or not (is_us(owner.value) or
                                               well_known(owner.value, _WIN_BUILTIN_ADMINISTRATORS_SID)):
                        raise KeyFileError("identity key file is readable by other accounts and owned by another user "
                                           "(fix its ACL)")
                    sd = owner_only_sd()
                    try:
                        present, defaulted, new_dacl = w.BOOL(), w.BOOL(), w.LPVOID()
                        if (not api["GetSecurityDescriptorDacl"](sd, ctypes.byref(present), ctypes.byref(new_dacl),
                                                                 ctypes.byref(defaulted)) or
                                api["SetSecurityInfo"](h, _SE_FILE_OBJECT, _DACL_SECURITY_INFORMATION |
                                                       _PROTECTED_DACL_SECURITY_INFORMATION, None, None,
                                                       new_dacl, None) != 0):
                            raise KeyFileError("cannot restrict identity key file permissions (set an owner-only ACL)")
                    finally:
                        api["LocalFree"](sd)
                    log.warning("identity key file %s was readable by other accounts; its ACL is now owner-only. If "
                                "other users could read it, rotate the key (this changes the node's peer id).", path)
            finally:
                api["LocalFree"](sdp)
            buf = ctypes.create_string_buffer(MAX_BYTES + 1)
            got = w.DWORD(0)
            if not api["ReadFile"](h, buf, MAX_BYTES + 1, ctypes.byref(got), None):
                raise KeyFileError("cannot read identity key file")
            if got.value > MAX_BYTES:
                raise KeyFileError("identity key file too large")
            return parse_seed(buf.raw[:got.value])
        finally:
            if buf is not None:
                ctypes.memset(buf, 0, ctypes.sizeof(buf))
            api["CloseHandle"](h)
    if open_err != _ERROR_FILE_NOT_FOUND:
        raise KeyFileError("cannot open identity key file")

    # Create: CREATE_NEW never opens or overwrites anything already at the path (including a planted reparse point),
    # and the owner-only protected DACL is applied atomically at creation (CWE-59, CWE-367, CWE-732).
    sd = owner_only_sd()
    try:
        sa = T["SECURITY_ATTRIBUTES"](ctypes.sizeof(T["SECURITY_ATTRIBUTES"]), sd, False)
        wh = api["CreateFileW"](path, _GENERIC_WRITE, 0, ctypes.byref(sa), _CREATE_NEW,
                                _FILE_ATTRIBUTE_NORMAL | _FILE_FLAG_WRITE_THROUGH, None)
    finally:
        api["LocalFree"](sd)
    if wh == invalid:
        raise KeyFileError("cannot create identity key file")
    seed = os.urandom(32)
    text = ctypes.create_string_buffer(seed.hex().encode("ascii") + b"\n", 65)
    try:
        put = w.DWORD(0)
        # Durable before use: a node that crashed right after first start must not come back with a new identity.
        ok = api["WriteFile"](wh, text, 65, ctypes.byref(put), None) and put.value == 65 and api["FlushFileBuffers"](wh)
    finally:
        ctypes.memset(text, 0, ctypes.sizeof(text))
        api["CloseHandle"](wh)
    if not ok:
        api["DeleteFileW"](path)
        raise KeyFileError("cannot write identity key file")
    return seed
