"""PyInstaller entry point for the packaged Node Manager (``p2p-node-manager.exe``, windowed, no console).

Purpose: the frozen program has no ``-m`` switch, so this tiny script calls the manager's CLI. Everything else,
including all security controls, lives in ``p2pmanager`` (see its module headers). Inputs are the command-line
arguments the installer's shortcut passes; nothing here touches untrusted data.
"""
import sys

from p2pmanager.__main__ import main

if __name__ == "__main__":
    sys.exit(main())
