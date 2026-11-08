"""P2P-AI Node Manager: a local, loopback-only dashboard (and later tray app) for any P2P-AI node.

Where it fits: the node daemons (Python, TypeScript, Go, Rust, C++) each expose the optional loopback status
server from NODE-SPEC section 9 (``GET /healthz``, ``GET /status``). This package reads those two endpoints and
serves a dashboard to the local browser, so one GUI works for every node language.

Trust boundaries:
- the browser talking to the manager (local, but other local users and web pages are untrusted: see server.py);
- the manager talking to the node's status server (loopback only, responses treated as untrusted data);
- the node.json file (read for display; secrets in it are never shown).

Security controls are listed in each module header. Dependencies: Python standard library only (no third-party
packages, so no supply-chain surface is added; CISA Secure by Design, NIST SSDF PW.4).
"""

VERSION = "0.1.0"
