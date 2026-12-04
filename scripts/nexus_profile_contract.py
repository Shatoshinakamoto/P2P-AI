#!/usr/bin/env python3
"""nexus_profile_contract.py - check the P2P-AI <-> NEXUS Engine p2p-ai profile contract on both sides (ADR-052).

Purpose:
    P2P-AI's Go node and Go gateway talk to a NEXUS Engine proxy in its ``p2p-ai`` profile (handshake, routes, C8
    limits, tool names, token-ledger headers, advert fields). Those facts live in two repositories, so they can drift
    apart silently. ``deploy/nexus/profile-contract.json`` pins them once. This script reads the constants straight
    from the sources and reports every difference:

      check   compare the contract with the P2P-AI sources (always) and, with --nexus-src, with a nexus-engine
              checkout; exit 1 on any difference
      show    print the facts read from the sources as JSON (for review when the contract must change)

    The nexus-engine repository can run the same script against its own tree (``--nexus-src .`` with
    ``--contract`` pointing at a copy of the contract), like scripts/nexus_parity_gate.py.

Inputs and trust boundaries:
    - Source files are read as text from fixed relative paths under the given roots, at most 4 MiB each; nothing is
      imported, compiled or executed. Numbers in Rust expressions such as ``4 * 1024 * 1024`` or ``131_072`` are
      parsed by a regular expression and multiplied; no ``eval`` (CWE-94).
    - Paths are resolved and must stay inside their root, so a symlink cannot make the script read elsewhere (CWE-22).
    - The contract file is parsed strictly: known keys only, fixed types (CWE-20).

Security controls:
    - No network access at all; no secrets are read or printed (the token rules are compared as numbers only).
    - Fail closed: a constant that cannot be found counts as drift, never as a match (CWE-636).
    - Output holds only names, numbers and short fixed messages (CWE-117).

Dependencies: Python 3.11+ standard library only.
"""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

MAX_FILE_BYTES = 4 * 1024 * 1024
CONTRACT_KEYS = {"format", "comment", "nexus_ref", "profile", "services", "limits", "tools", "telemetry_headers",
                 "advert_sandbox_os", "p2p_ai"}
LIMIT_NAMES = ("max_tokens", "max_body_bytes", "max_concurrent")

# --- nexus-engine sources (relative to the checkout root) ------------------------------------------------------
NX_LIB = "crates/nexus-p2p-profile/src/lib.rs"
NX_TOOLS = "crates/nexus-p2p-profile/src/tools.rs"
NX_NODE_CORE = "crates/nexus-p2p-profile/src/node_core.rs"
NX_PROXY_PROFILE = "crates/nexus-proxy/src/p2p_profile.rs"
NX_PROXY_MAIN = "crates/nexus-proxy/src/main.rs"
NX_PROXY_CHAT = "crates/nexus-proxy/src/routes/chat.rs"
NX_RUNTIME_SERVER = "crates/nexus-runtime/src/server.rs"

# --- P2P-AI sources (relative to the repository root) ----------------------------------------------------------
P_NODE_BACKEND = "P2P-AI-Nodes/Go/internal/node/nexus_backend.go"
P_NODE_ADVERT = "P2P-AI-Nodes/Go/internal/node/advert_role.go"
P_GW_ENGINE = "P2P-AI-Gateways/Go/internal/gateway/node_model_engine.go"
P_GW_TOOLS = "P2P-AI-Gateways/Go/internal/gateway/tool_names.go"
P_GW_ADVERT = "P2P-AI-Gateways/Go/internal/gateway/advert_role.go"
P_FLOW_SCHEMA = "P2P-AI-Gateways/Go/internal/flow/schema.go"


class ContractError(Exception):
    """A contract file or source tree that cannot be read."""


def read_text(root: Path, rel: str) -> str | None:
    """Return the text of root/rel, or None when it is missing. Refuses paths outside root (CWE-22)."""
    base = root.resolve()
    p = (base / rel).resolve()
    if base != p and base not in p.parents:
        raise ContractError(f"{rel}: resolves outside its root")
    if not p.is_file():
        return None
    if p.stat().st_size > MAX_FILE_BYTES:
        raise ContractError(f"{rel}: larger than {MAX_FILE_BYTES} bytes")
    return p.read_text(encoding="utf-8", errors="replace")


def rust_int(expr: str) -> int | None:
    """Value of a Rust integer expression made only of literals and '*' (e.g. ``64 * 1024 * 1024``)."""
    expr = expr.strip()
    if not re.fullmatch(r"[0-9_]+(\s*\*\s*[0-9_]+)*", expr):
        return None
    value = 1
    for part in expr.split("*"):
        value *= int(part.strip().replace("_", ""))
    return value


def str_array(text: str | None, name: str) -> list[str] | None:
    """Strings of a Rust ``const NAME: &[&str] = &[...]`` or ``[&str; N] = [...]`` array."""
    if text is None:
        return None
    m = re.search(r"const\s+" + re.escape(name) + r"\s*:\s*(?:&\[&str\]|\[&str;\s*\d+\])\s*=\s*&?\[(.*?)\];", text, re.S)
    if not m:
        return None
    return re.findall(r'"([^"\\]*)"', m.group(1))


def first(pattern: str, text: str | None, flags: int = 0) -> str | None:
    if text is None:
        return None
    m = re.search(pattern, text, flags)
    return m.group(1) if m else None


def first_int(pattern: str, text: str | None) -> int | None:
    v = first(pattern, text)
    return int(v.replace("_", "")) if v is not None else None


def nexus_facts(src: Path) -> dict[str, Any]:
    """Facts read from a nexus-engine checkout."""
    lib = read_text(src, NX_LIB)
    tools = read_text(src, NX_TOOLS)
    node_core = read_text(src, NX_NODE_CORE)
    proxy = read_text(src, NX_PROXY_PROFILE)
    main = read_text(src, NX_PROXY_MAIN)
    chat = read_text(src, NX_PROXY_CHAT)
    runtime = read_text(src, NX_RUNTIME_SERVER)
    limits: dict[str, Any] = {}
    for name in LIMIT_NAMES:
        env = "NEXUS_P2P_" + name.upper()
        block = first(r'(env\s*=\s*"' + env + r'".*?\))\]', main, re.S)
        if block is None:
            limits[name] = None
            continue
        dflt = first(r"default_value_t\s*=\s*([0-9_\s*]+?)\s*,", block)
        rng = re.search(r"range\(\s*([0-9_\s*]+?)\s*\.\.=\s*([0-9_\s*]+?)\s*\)", block)
        limits[name] = {
            "default": rust_int(dflt) if dflt else None,
            "min": rust_int(rng.group(1)) if rng else None,
            "max": rust_int(rng.group(2)) if rng else None,
            "env": env,
        }
    return {
        "profile": {
            "name": first(r'pub const PROFILE_NAME:\s*&str\s*=\s*"([^"]+)"', lib),
            "version": first_int(r"pub const PROFILE_VERSION:\s*u\d+\s*=\s*(\d+)", lib),
            "handshake_path": "/nexus/p2p/profile" if proxy and '"/nexus/p2p/profile"' in proxy else None,
            "min_token_bytes": first_int(r"pub const MIN_TOKEN_BYTES:\s*usize\s*=\s*([0-9_]+)", lib),
            "max_token_file_bytes": first_int(r"pub const MAX_TOKEN_FILE_BYTES:\s*u\d+\s*=\s*([0-9_]+)", lib),
        },
        "services": {
            "nexus-proxy": {"features": str_array(proxy, "PROXY_FEATURES"), "routes": str_array(proxy, "PROXY_ROUTES")},
            "nexus-runtime": {"features": str_array(runtime, "P2P_FEATURES")},
        },
        "limits": limits,
        "tools": {
            "known_copies": str_array(tools, "KNOWN_P2P_COPIES"),
            "max_request_tools": first_int(r"pub const MAX_REQUEST_TOOLS:\s*usize\s*=\s*([0-9_]+)", tools),
            "stage_id_max": first_int(r"id\.len\(\)\s*>\s*(\d+)", tools),
            "stage_copies_max": first_int(r"copies_arr\.len\(\)\s*>\s*(\d+)", tools),
            "stage_copy_name_max": first_int(r"'p2p\.stage\.copies' must be 1\.\.=(\d+) ASCII", tools),
        },
        "telemetry_headers": re.findall(r'headers\.insert\(\s*"(x-nexus-[a-z-]+)"', chat) if chat else None,
        "advert_sandbox_os": str_array(node_core, "P2P_SANDBOX_OS"),
    }


def go_map_keys(text: str | None, name: str) -> list[str] | None:
    """Keys of a Go ``var name = map[string]bool{"a": true, ...}``."""
    m = re.search(r"var\s+" + re.escape(name) + r"\s*=\s*map\[string\]bool\{(.*?)\}", text or "", re.S)
    return re.findall(r'"([^"\\]+)"\s*:', m.group(1)) if m else None


def p2p_facts(repo: Path) -> dict[str, Any]:
    """Facts read from the P2P-AI Go node, gateway and flow sources."""
    node = read_text(repo, P_NODE_BACKEND)
    gw = read_text(repo, P_GW_ENGINE)
    tools = read_text(repo, P_GW_TOOLS)
    flow = read_text(repo, P_FLOW_SCHEMA)
    tok = re.search(r"len\(tok\)\s*<\s*(\d+)\s*\|\|\s*len\(tok\)\s*>\s*(\d+)", node or "")
    prefixes = first(r"reQualifiedTool\s*=\s*regexp\.MustCompile\(`\^\(([a-z|]+)\)", tools)
    return {
        "profile": {
            "name": first(r'nexusProfile\s*=\s*"([^"]+)"', node),
            "version": first_int(r"nexusProfileVersion\s*=\s*(\d+)", node),
            "handshake_path": first(r'nexusHandshakePath\s*=\s*"([^"]+)"', node),
            "min_token_bytes": int(tok.group(1)) if tok else None,
            "max_token_file_bytes": int(tok.group(2)) if tok else None,
        },
        "node_required_service": first(r'nexusProxyService\s*=\s*"([^"]+)"', node),
        "node_tool_feature": first(r'NexusFeatureToolCallsOut\s*=\s*"([^"]+)"', node),
        "gateway_tool_feature": first(r'nexusToolCallsOut\s*=\s*"([^"]+)"', gw),
        "limits": {
            "max_tokens": {"default": first_int(r"NexusDefaultMaxTokens\s*=\s*(\d+)", node), "min": 1,
                           "max": first_int(r"nexusMaxTokensCap\s*=\s*(\d+)", node)},
            "max_body_bytes": {"default": first_int(r"NexusDefaultMaxBodyBytes\s*=\s*(\d+)", node),
                               "min": first_int(r"nexusMinBodyBytes\s*=\s*(\d+)", node),
                               "max": first_int(r"nexusMaxBodyBytesCap\s*=\s*(\d+)", node)},
            "max_concurrent": {"default": first_int(r"NexusDefaultMaxConcurrent\s*=\s*(\d+)", node), "min": 1,
                               "max": first_int(r"nexusMaxConcurrentCap\s*=\s*(\d+)", node)},
        },
        "ledger_headers": sorted(h.lower() for h in re.findall(r'read\("(X-Nexus-[A-Za-z-]+)"\)', node or "")),
        "tool_prefixes": prefixes.split("|") if prefixes else None,
        "flow_copy_kinds": re.findall(r'Copy[A-Za-z]+\s*=\s*"([a-z]+)"', flow or "") or None,
        "advert_sandbox_os_node": go_map_keys(read_text(repo, P_NODE_ADVERT), "advertSandboxOS"),
        "advert_sandbox_os_gateway": go_map_keys(read_text(repo, P_GW_ADVERT), "advertSandboxOS"),
    }


def load_contract(path: Path) -> dict[str, Any]:
    """Read and shape-check the contract file (strict, CWE-20)."""
    try:
        if path.stat().st_size > MAX_FILE_BYTES:
            raise ContractError("contract file too large")
        c = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as e:
        raise ContractError(f"cannot read the contract: {type(e).__name__}") from None
    if not isinstance(c, dict) or set(c) != CONTRACT_KEYS:
        raise ContractError("contract must have exactly the keys " + ", ".join(sorted(CONTRACT_KEYS)))
    if c["format"] != 1:
        raise ContractError("contract format must be 1")
    if not isinstance(c["nexus_ref"], str) or not re.fullmatch(r"[0-9a-f]{40}", c["nexus_ref"]):
        raise ContractError("nexus_ref must be a 40-hex commit")
    for name in LIMIT_NAMES:
        lim = c["limits"].get(name)
        if not isinstance(lim, dict) or not all(isinstance(lim.get(k), int) for k in ("default", "min", "max")):
            raise ContractError(f"limits.{name} needs whole default, min and max")
        if not lim["min"] <= lim["default"] <= lim["max"]:
            raise ContractError(f"limits.{name}: default outside min..max")
    for key in ("telemetry_headers", "advert_sandbox_os"):
        if not isinstance(c[key], list) or not all(isinstance(x, str) for x in c[key]):
            raise ContractError(f"{key} must be a list of strings")
    return c


def diff(label: str, want: Any, got: Any, problems: list[str]) -> None:
    """Record a problem when got differs from want (a missing value is always a problem)."""
    if got is None:
        problems.append(f"{label}: not found in the sources (wanted {json.dumps(want)})")
    elif got != want:
        problems.append(f"{label}: sources say {json.dumps(got)}, contract says {json.dumps(want)}")


def check_internal(c: dict[str, Any], problems: list[str]) -> None:
    """Consistency of the contract with itself: what P2P-AI uses must be what Nexus offers."""
    known = set(c["tools"]["known_copies"])
    p = c["p2p_ai"]
    for key in ("tool_prefixes", "flow_copy_kinds"):
        extra = sorted(set(p[key]) - known)
        if extra:
            problems.append(f"p2p_ai.{key}: {extra} are not NEXUS Engine copies {sorted(known)}")
    mapping = p["sandbox_os_to_copy"]
    if sorted(mapping) != sorted(c["advert_sandbox_os"]):
        problems.append("p2p_ai.sandbox_os_to_copy must map exactly the advert sandbox OS names")
    if not set(mapping.values()) <= known:
        problems.append("p2p_ai.sandbox_os_to_copy maps to a name that is not a NEXUS Engine copy")
    for svc, rec in c["services"].items():
        if p["gateway_tool_feature"] not in rec["features"]:
            problems.append(f"services.{svc}: lacks {p['gateway_tool_feature']}, so the gateway sends it no tools")
    if not set(p["ledger_headers"]) <= set(c["telemetry_headers"]):
        problems.append("p2p_ai.ledger_headers must be among telemetry_headers")
    if p["node_required_service"] not in c["services"]:
        problems.append("p2p_ai.node_required_service must be a contract service")


def check_p2p(c: dict[str, Any], f: dict[str, Any], problems: list[str]) -> None:
    """Compare the contract with the P2P-AI sources."""
    for k, v in c["profile"].items():
        diff(f"P2P-AI profile.{k}", v, f["profile"].get(k), problems)
    p = c["p2p_ai"]
    diff("P2P-AI node_required_service", p["node_required_service"], f["node_required_service"], problems)
    diff("P2P-AI node tool feature", p["gateway_tool_feature"], f["node_tool_feature"], problems)
    diff("P2P-AI gateway_tool_feature", p["gateway_tool_feature"], f["gateway_tool_feature"], problems)
    for name in LIMIT_NAMES:
        want = {k: c["limits"][name][k] for k in ("default", "min", "max")}
        got = f["limits"][name]
        diff(f"P2P-AI limits.{name}", want, None if None in got.values() else got, problems)
    diff("P2P-AI ledger_headers", sorted(p["ledger_headers"]), f["ledger_headers"] or None, problems)
    diff("P2P-AI tool_prefixes", sorted(p["tool_prefixes"]), sorted(f["tool_prefixes"]) if f["tool_prefixes"] else None, problems)
    diff("P2P-AI flow_copy_kinds", sorted(p["flow_copy_kinds"]),
         sorted(f["flow_copy_kinds"]) if f["flow_copy_kinds"] else None, problems)
    for side in ("node", "gateway"):
        got = f[f"advert_sandbox_os_{side}"]
        diff(f"P2P-AI {side} advertSandboxOS", sorted(c["advert_sandbox_os"]), sorted(got) if got else None, problems)


def check_nexus(c: dict[str, Any], f: dict[str, Any], problems: list[str]) -> None:
    """Compare the contract with a nexus-engine checkout."""
    for k, v in c["profile"].items():
        diff(f"nexus profile.{k}", v, f["profile"].get(k), problems)
    for svc, rec in c["services"].items():
        for k, v in rec.items():
            diff(f"nexus services.{svc}.{k}", v, f["services"].get(svc, {}).get(k), problems)
    for name in LIMIT_NAMES:
        diff(f"nexus limits.{name}", c["limits"][name], f["limits"].get(name), problems)
    for k, v in c["tools"].items():
        diff(f"nexus tools.{k}", v, f["tools"].get(k), problems)
    diff("nexus telemetry_headers", c["telemetry_headers"], f["telemetry_headers"] or None, problems)
    diff("nexus advert_sandbox_os", c["advert_sandbox_os"], f["advert_sandbox_os"], problems)


def run_check(contract: Path, repo: Path, nexus_src: Path | None) -> list[str]:
    c = load_contract(contract)
    problems: list[str] = []
    check_internal(c, problems)
    check_p2p(c, p2p_facts(repo), problems)
    if nexus_src is not None:
        if not nexus_src.is_dir():
            raise ContractError("--nexus-src is not a directory")
        check_nexus(c, nexus_facts(nexus_src), problems)
    return problems


def main(argv: list[str] | None = None) -> int:
    here = Path(__file__).resolve().parent.parent
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    for name in ("check", "show"):
        sp = sub.add_parser(name)
        sp.add_argument("--contract", type=Path, default=here / "deploy/nexus/profile-contract.json")
        sp.add_argument("--repo", type=Path, default=here, help="P2P-AI repository root (default: this checkout)")
        sp.add_argument("--nexus-src", type=Path, default=None, help="a nexus-engine checkout to compare too")
    args = ap.parse_args(argv)
    try:
        if args.cmd == "show":
            out: dict[str, Any] = {"p2p_ai": p2p_facts(args.repo)}
            if args.nexus_src is not None:
                out["nexus"] = nexus_facts(args.nexus_src)
            print(json.dumps(out, indent=2, sort_keys=True))
            return 0
        problems = run_check(args.contract, args.repo, args.nexus_src)
    except ContractError as e:
        print(f"error: {e}", file=sys.stderr)
        return 2
    sides = "P2P-AI and nexus-engine" if args.nexus_src is not None else "P2P-AI (no --nexus-src given)"
    if problems:
        for p in problems:
            print("DRIFT " + p)
        print(f"{len(problems)} difference(s) between the contract and {sides}")
        return 1
    print(f"contract matches {sides}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
