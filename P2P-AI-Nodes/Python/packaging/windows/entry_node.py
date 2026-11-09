"""PyInstaller entry point for the packaged Python node (``p2pnode.exe``, console program).

Purpose: the manager starts this program next to itself (``supervisor.default_node_argv``) with a hidden console,
so the console tools the node runs for hardware detection share that console instead of opening windows. All node
behaviour and its security controls live in ``p2pnode`` (NODE-SPEC; see P2P-AI-Nodes/docs/SECURITY.md).
"""
import sys

from p2pnode.__main__ import main

if __name__ == "__main__":
    sys.exit(main())
