#!/usr/bin/env python3
"""Hole punching through two NATs in containers (ADR-026 phase 2): deploy/compose.punch-test.yml.

Purpose (docs/commands/punch-nat-e2e.md): prove that p2preach serve (behind NAT A) and p2preach dial (behind NAT B)
find a direct QUIC path through both NATs after the first connection went through the relay, that new connections
use it, and that with a symmetric NAT on one side the punch fails cleanly and the relay keeps carrying the traffic.

Scenarios (each from a clean stack):
    cone       both routers use plain MASQUERADE (port-preserving): the punch must succeed; a 4 MiB download goes
               over QUIC; the relay saw the punch; the gateway agent served a QUIC stream.
    symmetric  router B uses MASQUERADE --random-fully (a new port per destination): the punch must fail; the
               download still works through the relay.
    rendezvous      ADR-026 phase 3b, overlay deploy/compose.punch-rendezvous.yml: no relay at all; the agents signal
                    through `p2preach rendezvous` (Go) and get their public address from `p2preach stun-serve`. The
                    first connection must already go over the punched QUIC path.
    rendezvous-dir  the same with the TypeScript discovery directory as the rendezvous (DIRECTORY_REACH_RENDEZVOUS=on),
                    which proves the Go agents and the TypeScript server speak the same protocol.
    portmap    ADR-026 phase 4, overlay deploy/compose.punch-portmap.yml: router A runs miniupnpd (PCP, NAT-PMP), NAT B
               is symmetric; the gateway agent maps its UDP punch port and the punch succeeds; the mapping is deleted
               when the agent stops.
    portmap-tcp  phase 4b, overlays compose.punch-portmap.yml and compose.punch-portmap-tcp.yml: router B drops all
               UDP from its LAN; the gateway agent runs --punch-tcp, maps its UDP and TCP ports, and the dialer's
               direct path is TLS over TCP (path=tcp); both mappings are deleted when the agent stops.
    ipv6       rank 8, overlay deploy/compose.punch-ipv6.yml: every network is dual-stack, IPv6 has no NAT but stateful
               firewalls, the agents reach the relay over IPv6 only and router B drops IPv4 UDP; the punch must
               succeed over IPv6 (router B's IPv6 UDP counter > 0) and the second download go over QUIC.
    python-cone, python-symmetric  ADR-026 phase 2b, overlay deploy/compose.punch-python.yml: agent-b is the Python
                    node's own dialer (p2pnode/reach.py + reach_quic.py with aioquic) instead of `p2preach dial`; the
                    relay and the gateway agent stay Go. The same checks as cone and symmetric (interop through two
                    real NATs).

Inputs: the checkout (images are built from it unless --no-build), Docker with Compose 2.24+, --scenario, --out.
Outputs: PASS/FAIL lines and a summary; with --out, each scenario's container logs and summary.json.
Exit 0 when every check passed, 1 when a check failed, 2 on a setup error.
Trust boundaries: everything runs on throw-away Docker networks with a throw-away relay certificate and gateway key
made inside volumes; nothing is published on the host. The logs hold no secret (the agents never log keys) and only
the test networks' documentation-range addresses.
Security notes: argument lists only, never a shell string (CWE-78); fixed environment values; the stack and its
volumes are removed at the end, also after a failure (CWE-459).
Dependencies: Python 3.9+ standard library and Docker.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path

# Container engine: docker or podman, from P2P_CONTAINER_ENGINE (docs/features/container-engines.md).
# SECURITY: container_engine.choose() returns one of two fixed command names, never text from the environment
# (CWE-78, CWE-88).
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import container_engine  # noqa: E402


def ctr() -> str:
    """The container engine command to run ("docker" or "podman"); Docker when neither is installed."""
    return container_engine.choose(fallback="docker")


ROOT = Path(__file__).resolve().parent.parent
COMPOSE = ROOT / "deploy" / "compose.punch-test.yml"
RV_COMPOSE = ROOT / "deploy" / "compose.punch-rendezvous.yml"
PM_COMPOSE = ROOT / "deploy" / "compose.punch-portmap.yml"
PY_COMPOSE = ROOT / "deploy" / "compose.punch-python.yml"
PMT_COMPOSE = ROOT / "deploy" / "compose.punch-portmap-tcp.yml"  # phase 4b: UDP blocked at NAT B, --punch-tcp
V6_COMPOSE = ROOT / "deploy" / "compose.punch-ipv6.yml"  # rank 8: IPv6 direct path (no NAT, stateful firewalls)
# Rendezvous scenarios: (service, URL). Fixed values (no user input reaches Compose, CWE-78).
RV_SCENARIOS = {"rendezvous": ("rendezvous", "https://rv.test:8444/"), "rendezvous-dir": ("directory", "https://dir.test:8787/")}
PROJECT = "p2p-punch-test"
ID_RE = re.compile(r"^[0-9a-f]{40}$")


class Run:
    """One scenario: the Compose project with its environment, and the checks."""

    def __init__(self, scenario: str, build: bool):
        self.scenario, self.build = scenario, build
        # python-<base>: the base scenario with the Python node's dialer as agent-b (phase 2b).
        self.base = scenario.removeprefix("python-")
        self.env = {**os.environ, "PUNCH_TEST_ID": "0" * 40,
                    "PUNCH_TEST_NAT_B_FLAGS": "--random-fully" if self.base in ("symmetric", "portmap") else "",
                    "PUNCH_TEST_RV": RV_SCENARIOS.get(scenario, ("", "https://rv.test:8444/"))[1]}
        self.files = ["-f", str(COMPOSE)] + (["-f", str(RV_COMPOSE)] if scenario in RV_SCENARIOS else []) + \
            (["-f", str(PM_COMPOSE)] if scenario in ("portmap", "portmap-tcp") else []) + \
            (["-f", str(PMT_COMPOSE)] if scenario == "portmap-tcp" else []) + \
            (["-f", str(V6_COMPOSE)] if scenario == "ipv6" else []) + \
            (["-f", str(PY_COMPOSE)] if scenario.startswith("python-") else [])
        self.passed, self.failed, self.checks = 0, 0, []

    def dc(self, *a: str, timeout: int = 600) -> subprocess.CompletedProcess:
        return subprocess.run([ctr(), "compose", "-p", PROJECT, *self.files, *a], env=self.env,
                              capture_output=True, text=True, timeout=timeout)

    def check(self, ok: bool, text: str) -> bool:
        line = f"{'PASS' if ok else 'FAIL'}: [{self.scenario}] {text}"
        print(line, flush=True)
        self.checks.append({"ok": bool(ok), "check": text})
        if ok:
            self.passed += 1
        else:
            self.failed += 1
        return ok

    def logs(self, svc: str) -> str:
        r = self.dc("logs", "--no-color", svc, timeout=60)
        return r.stdout + r.stderr

    def wait_log(self, svc: str, pattern: str, seconds: float) -> bool:
        end = time.monotonic() + seconds
        while time.monotonic() < end:
            if re.search(pattern, self.logs(svc)):
                return True
            time.sleep(1)
        return False

    def fetch(self) -> tuple[bool, float]:
        """Download the 4 MiB blob through agent-b's local forwarder; return (ok, seconds)."""
        t0 = time.monotonic()
        r = self.dc("exec", "-T", "netns-b", "sh", "-c",
                    "wget -q -O - http://127.0.0.1:18090/blob | wc -c", timeout=120)
        took = time.monotonic() - t0
        return r.returncode == 0 and r.stdout.strip() == "4194304", took


def scenario(name: str, args) -> Run:
    run = Run(name, not args.no_build)
    run.dc("down", "-v", "--remove-orphans", timeout=300)
    try:
        if run.build:
            r = run.dc("build", timeout=1800)
            if not run.check(r.returncode == 0, "images build (reach from this checkout, helper)"):
                print((r.stdout + r.stderr)[-3000:])
                return run
        r = run.dc("run", "--rm", "keygen", timeout=120)
        lines = r.stdout.split()
        gid = lines[0] if lines else ""
        if not run.check(r.returncode == 0 and bool(ID_RE.match(gid)), "keygen made the gateway key (id printed)"):
            print((r.stdout + r.stderr)[-2000:])
            return run
        run.env["PUNCH_TEST_ID"] = gid
        if name in RV_SCENARIOS:
            rendezvous_checks(run, name, gid)
            return run
        r = run.dc("up", "-d", "relay", "router-a", "router-b", "netns-a", "web-a", "agent-a", "netns-b", "agent-b",
                   timeout=600)
        if not run.check(r.returncode == 0, "stack up (relay, two NATs, two agents)"):
            print((r.stdout + r.stderr)[-3000:])
            return run
        run.check(run.wait_log("relay", rf"kind=register gateway={gid} outcome=ok", 30),
                  "the gateway agent behind NAT A registered at the relay")
        if args.capture:
            # Diagnostics only: the routers' UDP packets (documentation-range test addresses) into their tmpfs.
            for svc in ("router-a", "router-b"):
                run.dc("exec", "-d", svc, "sh", "-c", "tcpdump -n -l -i any -c 400 udp > /run/udp.txt 2>&1", timeout=60)
            time.sleep(2)
        if name == "portmap":
            run.check(run.wait_log("agent-a", r"reach portmap kind=map transport=udp outcome=ok proto=(pcp|natpmp)", 20),
                      "the gateway agent mapped its punch port on router A (PCP or NAT-PMP)")
            run.check(portmap_rules(run) == ["udp"], "router A holds exactly one mapping, UDP, to the agent (R9)")
        if name == "portmap-tcp":
            run.check(run.wait_log("agent-a", r"reach tcp kind=listen outcome=ok port=\d+ mapped=true", 20),
                      "the gateway agent opened its TLS-over-TCP listener on the punch port number")
            run.check(run.wait_log("agent-a", r"reach portmap kind=map transport=udp outcome=ok", 20) and
                      run.wait_log("agent-a", r"reach portmap kind=map transport=tcp outcome=ok", 20),
                      "the gateway agent mapped its UDP punch port and its TCP listener on router A")
            rules = portmap_rules(run)
            run.check(rules is not None and sorted(rules) == ["tcp", "udp"],
                      f"router A holds exactly two mappings, the agent's own UDP and TCP port (R9): {rules}")
        # The dialer must listen before the first download: the Go agent does at once, the Python dialer (phase 2b)
        # after its interpreter has started. Both log one line when their loopback listener is up.
        run.check(run.wait_log("agent-b", r"reaches .* \(connect with TLS server name|in-process", 30),
                  "the dialer behind NAT B is listening")
        ok, took = run.fetch()
        run.check(ok, f"first download (4 MiB) through the relay ({took:.1f} s)")
        run.check(run.wait_log("agent-b", r"p2preach dial outcome=ok path=relay", 10), "the first connection used the relay")
        if run.base in ("cone", "portmap", "portmap-tcp", "ipv6"):
            # phase 4b (portmap-tcp): UDP is blocked at NAT B, so the direct path found is TLS over TCP, not QUIC.
            path = "tcp" if name == "portmap-tcp" else "quic"
            note = {"portmap": " (NAT B symmetric)", "portmap-tcp": " (UDP blocked at NAT B: the TCP path)",
                    "ipv6": " (IPv6, through both stateful firewalls)"}.get(name, "")
            # The Python dialer's punch line has no path= (QUIC only); the Go dialer's names it.
            punch_re = rf"kind=punch gateway={gid} outcome=ok" + (" path=tcp" if path == "tcp" else "")
            run.check(run.wait_log("agent-b", punch_re, 20),
                      "the punch through both NATs succeeded" + note)
            ok, took = run.fetch()
            run.check(ok, f"second download (4 MiB) after the punch ({took:.1f} s)")
            run.check(run.wait_log("agent-b", rf"p2preach dial outcome=ok path={path}", 10),
                      f"the second connection used {'TLS over TCP' if path == 'tcp' else 'QUIC'}")
            # Phase 5b per-link stats: the dialer's line names the gateway (its id, no address) and the direct path's
            # round trip; the Python dialer logs gateway= but no rtt_ms= yet.
            run.check(run.wait_log("agent-b", rf"p2preach dial outcome=ok path={path} (rtt_ms=\d+ )?bytes_up=\d+ bytes_down=\d+ "
                                              rf"ms=\d+ gateway={gid}", 10),
                      "the dialer logged the link's gateway id and round trip (phase 5b)")
            run.check(run.wait_log("agent-a", rf"reach {path} kind=stream port=8090 outcome=ok", 10),
                      f"the gateway agent served a {path.upper()} stream to its forwarded port")
            run.check(bool(re.search(rf"kind=punch gateway={gid} outcome=ok", run.logs("relay"))),
                      "the relay carried the signed offer and answer")
            if name == "portmap-tcp":
                run.check(not re.search(r"path=quic", run.logs("agent-b")),
                          "no QUIC path was used (UDP really was blocked)")
            if name == "ipv6":
                n = v6_udp_count(run)
                run.check(n is not None and n > 0,
                          f"the direct path went over IPv6 (router B forwarded {n} IPv6 UDP packets from its LAN)")
            if name in ("portmap", "portmap-tcp"):
                want = 2 if name == "portmap-tcp" else 1
                run.dc("stop", "-t", "10", "agent-a", timeout=120)
                run.check(len(re.findall(r"reach portmap kind=delete transport=(?:udp|tcp) outcome=ok",
                                         run.logs("agent-a"))) == want,
                          f"the gateway agent deleted its {want} mapping(s) when it stopped")
                run.check(portmap_rules(run) == [], "router A holds no mapping after the agent stopped (R9)")
        else:
            run.check(run.wait_log("agent-b", rf"kind=punch gateway={gid} outcome=failed", 25),
                      "the punch through a symmetric NAT failed cleanly")
            ok, took = run.fetch()
            run.check(ok, f"second download (4 MiB) still works ({took:.1f} s)")
            run.check(run.wait_log("agent-b", r"p2preach dial outcome=ok path=relay(?s:.*)path=relay", 10),
                      "the second connection used the relay again")
        # SECURITY: no key material or private address in the agents' logs (CWE-532).
        text = run.logs("agent-a") + run.logs("agent-b") + run.logs("relay")
        run.check(not re.search(r"10\.81\.|198\.18\.0\.|2001:db8:", text), "no address in the agents' or relay's logs")
        return run
    finally:
        if args.out is not None:
            d = args.out / name
            d.mkdir(parents=True, exist_ok=True)
            svcs = ("relay", "agent-a", "agent-b", "router-a", "router-b", "web-a")
            if name in RV_SCENARIOS:
                svcs = (RV_SCENARIOS[name][0], "stun", "agent-a", "agent-b", "router-a", "router-b", "web-a")
            for svc in svcs:
                (d / f"{svc}.log").write_text(run.logs(svc))
            # Diagnostics: each router's NAT rules with packet counters and its UDP connection-tracking entries.
            for svc in ("router-a", "router-b"):
                r = run.dc("exec", "-T", svc, "sh", "-c",
                           "iptables -t nat -L POSTROUTING -v -n -x; iptables -L FORWARD -v -n -x; ip6tables -L FORWARD -v -n -x 2>&1; "
                           "conntrack -L -p udp 2>&1; "
                           "cat /run/udp.txt 2>/dev/null",
                           timeout=60)
                (d / f"{svc}-nat.txt").write_text(r.stdout + r.stderr)
        if not args.keep:
            run.dc("down", "-v", "--remove-orphans", timeout=300)


def v6_udp_count(run: Run) -> int | None:
    """Packets counted by router B's IPv6 UDP accept rule for its LAN (compose.punch-ipv6.yml); None if unreadable."""
    r = run.dc("exec", "-T", "router-b", "ip6tables", "-L", "FORWARD", "-v", "-n", "-x", timeout=60)
    if r.returncode != 0:
        return None
    for ln in r.stdout.splitlines():
        f = ln.split()
        if len(f) > 3 and f[2] == "ACCEPT" and f[3] in ("udp", "17") and "2001:db8:b::/64" in f:
            return int(f[0]) if f[0].isdigit() else None
    return None


def portmap_rules(run: Run) -> list[str] | None:
    """The protocols of the DNAT rules that miniupnpd holds on router A (phase 4), e.g. ["udp"]; None if unreadable,
    so a router that is down never passes as "no mapping"."""
    r = run.dc("exec", "-T", "router-a", "nft", "list", "chain", "inet", "filter", "prerouting_miniupnpd", timeout=60)
    if r.returncode != 0:
        return None
    # nft prints the protocol match as the raw IP header byte: "@nh,72,8 0x11" is UDP (17), "0x6" TCP (6).
    def proto(ln: str) -> str:
        if " udp " in f" {ln} " or "@nh,72,8 0x11 " in ln:
            return "udp"
        return "tcp" if " tcp " in f" {ln} " or "@nh,72,8 0x6 " in ln else "other"
    return [proto(ln) for ln in r.stdout.splitlines() if " dnat " in f" {ln} " and "10.81.1.10:" in ln]


def rendezvous_checks(run: Run, name: str, gid: str) -> None:
    """Phase 3b: no relay; the rendezvous is the only signaling and the punched QUIC path the only path."""
    rv = RV_SCENARIOS[name][0]
    r = run.dc("up", "-d", "stun", rv, "router-a", "router-b", "netns-a", "web-a", "agent-a", "netns-b", "agent-b",
               timeout=600)
    if not run.check(r.returncode == 0, f"stack up (no relay; {rv} and a STUN server, two NATs, two agents)"):
        print((r.stdout + r.stderr)[-3000:])
        return
    run.check(run.wait_log(rv, rf"kind=register gateway={gid} outcome=ok", 40),
              f"the gateway agent behind NAT A registered at the {rv} (signed registration)")
    run.check(run.wait_log("agent-a", rf"reach rendezvous kind=register n=1 outcome=ok gateway={gid}", 10),
              "the gateway agent reports its registration")
    run.check(not re.search(r"relay\.test", run.logs("agent-a") + run.logs("agent-b")), "neither agent uses a relay")
    ok, took = run.fetch()
    run.check(ok, f"first download (4 MiB) with no relay ({took:.1f} s)")
    run.check(run.wait_log("agent-b", rf"kind=punch gateway={gid} outcome=ok", 15),
              "the punch through both NATs succeeded on the first connection")
    run.check(run.wait_log("agent-b", r"p2preach dial outcome=ok path=quic", 10), "the first connection used QUIC")
    run.check(run.wait_log(rv, rf"kind=connect gateway={gid} outcome=ok", 10),
              f"the {rv} carried the offer and the signed answer")
    run.check(run.wait_log("agent-a", r"reach quic kind=stream port=8090 outcome=ok", 10),
              "the gateway agent served a QUIC stream to its forwarded port")
    ok, took = run.fetch()
    run.check(ok, f"second download (4 MiB) ({took:.1f} s)")
    run.check(run.wait_log("agent-b", r"p2preach dial outcome=ok path=quic(?s:.*)path=quic", 10),
              "the second connection used QUIC too")
    # SECURITY: no key material or private address in the agents' or the rendezvous's logs (CWE-532).
    text = run.logs("agent-a") + run.logs("agent-b") + run.logs(rv)
    run.check(not re.search(r"10\.81\.|198\.18\.0\.", text), f"no address in the agents' or {rv}'s logs")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--scenario", choices=("cone", "symmetric", "both", "rendezvous", "rendezvous-dir", "portmap",
                                                 "portmap-tcp", "ipv6", "python-cone", "python-symmetric", "python",
                                                 "all"),
                    default="both")
    ap.add_argument("--no-build", action="store_true", help="use p2p-ai/reach:dev and p2p-ai/punch-test:dev as built")
    ap.add_argument("--out", type=Path, default=None, help="write logs and summary.json here")
    ap.add_argument("--keep", action="store_true", help="leave the last stack running")
    ap.add_argument("--capture", action="store_true", help="record the routers' UDP packets (tcpdump) into --out")
    args = ap.parse_args()
    if subprocess.run([ctr(), "compose", "version"], capture_output=True).returncode != 0:
        print("docker compose is required", file=sys.stderr)
        return 2
    sets = {"both": ("cone", "symmetric"), "python": ("python-cone", "python-symmetric"),
            "all": ("cone", "symmetric", "rendezvous", "rendezvous-dir", "portmap", "portmap-tcp", "ipv6", "python-cone",
                    "python-symmetric")}
    runs = [scenario(s, args) for s in sets.get(args.scenario, (args.scenario,))]
    passed, failed = sum(r.passed for r in runs), sum(r.failed for r in runs)
    print(f"punch-nat-e2e: {passed} passed, {failed} failed")
    if args.out is not None:
        args.out.mkdir(parents=True, exist_ok=True)
        (args.out / "summary.json").write_text(json.dumps(
            {"passed": passed, "failed": failed, "runs": [{"scenario": r.scenario, "checks": r.checks} for r in runs]},
            indent=1) + "\n")
    return 0 if failed == 0 and passed > 0 else 1


if __name__ == "__main__":
    sys.exit(main())
