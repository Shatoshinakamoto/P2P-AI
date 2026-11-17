"""Built-in MCP toolkits of the Python node (data only).

Purpose: holds the files of the fs-workspace toolkit (``fs_workspace/*.mjs``), the same JavaScript MCP server the Go
node embeds (``P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace``). ``p2pnode/toolkit.py`` reads them, checks each
file against a pinned SHA-256 and copies them into a private folder before ``p2pnode/toolhost.py`` starts Node.js on
them. Nothing here is imported or executed by Python.

Security: the files are part of the reviewed source tree; a changed file no longer matches its pinned digest, so the
tool host refuses to start it (NIST SI-7, CWE-494). ``tests/test_toolhost.py`` checks this copy equals the Go node's.
"""
