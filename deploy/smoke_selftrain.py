"""Self-training smoke test (TEST ONLY) for deploy/compose.yml + deploy/compose.multi.yml, stdlib only.

Where it fits: ADR-023 (docs/features/network-self-training.md), the Docker check of idle evaluation jobs. The native
check (scripts/selftrain_e2e.py) runs the gateway and one node as plain processes; this one runs them as the hardened
containers of the compose stack, with the node opt-in set through the container's environment
(P2P_NODE_SELF_TRAINING=1, read by deploy/node-native-entrypoint.sh). scripts/p2p.py docker-selftrain starts the
two-node stack with GATEWAY_SELF_TRAINING=true and both nodes opted in, then runs this script once:

  1. the gateway's score view answers the admin key with self-training on, and refuses a request without a key;
  2. within SMOKE_SELFTRAIN_WAIT_S (default 300, 60-900) at least one score row appears: every row has 8 graded tasks,
     all four task categories, 0 to 2 passed (the mock echoes the prompt), trust level trusted, one of the stack's
     two models;
  3. the eval generations the two mocks served add up to exactly 8 per stored run (no request reached a mock that
     was not an eval: this script sends no chat), and nothing is still in flight;
  4. the admin pause switch is accepted and shown, then resume.

Env: SMOKE_GATEWAY, GATEWAY_ADMIN_KEY, SMOKE_MODEL (as deploy/smoke.py, whose helpers are reused), SMOKE_MODEL_B,
SMOKE_MOCK_A_URL, SMOKE_MOCK_B_URL, SMOKE_SELFTRAIN_WAIT_S.

Security: a test client on the private compose network. Inputs are validated before use: model names against the
runtime's name alphabet, URLs as http(s) without userinfo (smoke._http_url), the wait as an integer in range
(CWE-20). The admin key is sent only as a bearer header and nothing secret is printed (CWE-532). The checks assert
the privacy rule of the score store: rows hold counts only (no prompt, no answer, no node name; NIST AC-4 as a test).
"""
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request

import smoke
from smoke import ADMIN, call, check, js

MODEL_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}")
VIEW = "/v1/experimental/self-training"


def need(name, value, pattern):
    """Return value when it fully matches pattern; otherwise stop with exit 2 (fail closed, CWE-20)."""
    if not pattern.fullmatch(value or ""):
        print(f"{name} is not valid", file=sys.stderr)
        sys.exit(2)
    return value


MODEL_A = need("SMOKE_MODEL", smoke.MODEL, MODEL_RE)
MODEL_B = need("SMOKE_MODEL_B", os.environ.get("SMOKE_MODEL_B", "mock-model-b:1b"), MODEL_RE)
MOCK_A = smoke._http_url("SMOKE_MOCK_A_URL", os.environ.get("SMOKE_MOCK_A_URL", "http://mock-ollama:11434"))
MOCK_B = smoke._http_url("SMOKE_MOCK_B_URL", os.environ.get("SMOKE_MOCK_B_URL", "http://mock-ollama-b:11434"))
try:
    WAIT_S = int(os.environ.get("SMOKE_SELFTRAIN_WAIT_S", "300"))
except ValueError:
    WAIT_S = 0
if not 60 <= WAIT_S <= 900:
    print("SMOKE_SELFTRAIN_WAIT_S must be 60-900", file=sys.stderr)
    sys.exit(2)


def generations(url):
    """Generations per model served by the mock at ``url`` (GET /mock/stats); {} when it does not answer."""
    try:
        with urllib.request.urlopen(url + "/mock/stats", timeout=10) as r:  # noqa: S310 - validated private URL
            g = js(r.read(1 << 20)).get("generations")
            return g if isinstance(g, dict) else {}
    except (OSError, urllib.error.URLError):
        return {}


def view():
    """The gateway's score view with the admin key: (status, parsed body)."""
    s, raw = call("GET", VIEW, ADMIN)
    return s, js(raw)


def main() -> int:
    s, v = view()
    check("selftrain: the score view answers the admin key with self-training on", s == 200 and v.get("enabled") is True, s)
    s, _ = call("GET", VIEW)
    check("selftrain: the score view refuses a request without a key", s == 401, s)

    # The nodes report idle after P2P_NODE_SELF_TRAINING_IDLE_AFTER_S (the runner sets 60), then the gateway sends
    # one eval_job per due model.
    deadline = time.monotonic() + WAIT_S
    while time.monotonic() < deadline:
        s, v = view()
        if s == 200 and int(v.get("total") or 0) >= 1 and int(v.get("in_flight") or 0) == 0:
            break
        time.sleep(3)
    rows = v.get("scores") or []
    check(f"selftrain: at least one score row within {WAIT_S} s", s == 200 and len(rows) >= 1,
          f"total={v.get('total')} counters={v.get('counters')}")
    if not rows:
        return 1
    good = all(r.get("tasks") == 8 and int(r.get("runs") or 0) >= 1 and 0 <= int(r.get("passed", -1)) <= 2 * int(r.get("runs") or 0)
               and r.get("trust") == "trusted" and r.get("model") in (MODEL_A, MODEL_B)
               and set(r.get("by_category") or {}) == {"arith", "string", "json", "code"} for r in rows)
    check("selftrain: every row has 8 graded tasks, all four categories, 0-2 passed per run, trust trusted, a stack model", good)
    text = json.dumps(rows)
    check("selftrain: rows hold counts only (no prompt, no answer, no node name)",
          "What is" not in text and "echo" not in text and "compose-node" not in text)
    runs = sum(int(r.get("runs") or 0) for r in rows)
    served = sum(int(n) for n in generations(MOCK_A).values()) + sum(int(n) for n in generations(MOCK_B).values())
    check("selftrain: the mocks served exactly 8 generations per stored run", served == 8 * runs, f"runs={runs} served={served}")
    c = v.get("counters") or {}
    check("selftrain: gateway counters: completed equals sent, none in flight",
          c.get("sent") == c.get("completed") and v.get("in_flight") == 0, c)

    s, raw = call("POST", "/v1/admin/self-training/pause", ADMIN)
    _, v = view()
    check("selftrain: admin pause is accepted and shown", s == 200 and js(raw).get("paused") is True and v.get("paused") is True, s)
    s, _ = call("POST", "/v1/admin/self-training/resume", ADMIN)
    _, v = view()
    check("selftrain: admin resume is accepted and shown", s == 200 and v.get("paused") is False, s)
    failed = smoke.results.count(False)
    print(f"selftrain smoke: {len(smoke.results) - failed} passed, {failed} failed", flush=True)
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
