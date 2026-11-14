"""PyInstaller entry point for the packaged Node Manager (``p2p-node-manager``, windowed, no console).

Purpose: the frozen program has no ``-m`` switch, so this tiny script calls the manager's CLI. Everything else,
including all security controls, lives in ``p2pmanager`` (see its module headers). Inputs are the command-line
arguments that the installer's shortcut, menu entry or LaunchAgent passes.

macOS: Finder starts an app bundle without arguments (old versions add a ``-psn_<n>`` process serial number). Then
the manager starts with the per-user defaults that packaging/macos/install.sh also uses: ``--config
~/Library/Application Support/P2P-AI-Node/node.json --tray``. The data folder is created with mode 0700, so other
local users cannot read the node's key or token (NIST SC-28, CWE-732). Nothing here reads untrusted data: HOME
comes from the signed-in user's own environment.
"""
import os
import posixpath
import sys

from p2pmanager.__main__ import main


def macos_default_args(argv, home):
    """Return the manager arguments for a start from Finder, or ``argv`` unchanged.

    Args:
        argv (list[str]): the program's arguments without the program name.
        home (str): the user's home folder (absolute path).
    Returns:
        list[str]: ``argv`` without Finder's ``-psn_`` argument; when nothing else is left, the default
        ``["--config", <home>/Library/Application Support/P2P-AI-Node/node.json, "--tray"]``.
    Security: only the exact ``-psn_<digits>`` form is dropped, so no other argument is ever ignored.
    """
    args = [a for a in argv if not (a.startswith("-psn_") and a[5:].replace("_", "").isdigit())]
    if args:
        return args
    # macOS paths are POSIX paths: posixpath keeps "/" when this file is imported on Windows too (the shared
    # entry and its tests run on all three builds).
    data = posixpath.join(home, "Library", "Application Support", "P2P-AI-Node")
    return ["--config", posixpath.join(data, "node.json"), "--tray"]


def _ensure_private_dir(path):
    """Create ``path`` (and parents) if missing and make it owner-only (0700). SECURITY: CWE-732."""
    os.makedirs(path, mode=0o700, exist_ok=True)
    os.chmod(path, 0o700)


if __name__ == "__main__":
    argv = sys.argv[1:]
    if sys.platform == "darwin" and getattr(sys, "frozen", False):
        home = os.path.expanduser("~")
        default = macos_default_args([], home)
        argv = macos_default_args(argv, home)
        if argv == default:
            # Started from Finder (or with exactly the defaults): make sure the private data folder exists.
            _ensure_private_dir(os.path.dirname(default[1]))
    sys.exit(main(argv))
