#!/usr/bin/env python3
"""isolation_probe.py -- check from inside a container that its network reaches only what it should.

Purpose: the all-in-one volunteer stack (deploy/volunteer/compose.yml) keeps every container on internal
Docker networks, so a job, a web page or a model cannot reach the volunteer's LAN, router, host or the cloud
metadata service. This script turns that promise into a test. Compose runs it as the `probe-*` services
(profile "probe"), each attached to the same network as a real container; setup.sh runs them after every
start, and the cloud and PC checks archive their output (docs/commands/isolation-probe.md).

What it checks, from where it runs:
  1. Routing: an internal network has no default route. A default route is a finding. Each subnet's .1
     address (where Docker puts the host's side of a bridge) is tested on common host ports, unless
     Docker's DNS names it as a peer container (on a bridge without a host address, inhibit_ipv4).
  2. Must fail: TCP connections to addresses that must stay out of reach. Always included: cloud metadata
     (169.254.169.254:80), public internet addresses (1.1.1.1:443, 8.8.8.8:53), common router addresses,
     host.docker.internal and this network's own gateway address on common service ports. Plus PROBE_MUST_FAIL.
  3. Must pass: TCP connections the container needs (PROBE_MUST_PASS), so a probe that reaches nothing
     because everything is broken does not count as isolated.
  4. DNS: whether a public name resolves from here. Reported as "warn" (a resolver that forwards could carry
     data out in names); it fails the run only with PROBE_DNS_MUST_FAIL=1.

Inputs (environment, set by compose.yml from .env written by setup.sh; trusted configuration, still
allow-list validated, CWE-20): PROBE_NAME (label, [a-z0-9_-]{1,32}), PROBE_MUST_FAIL and PROBE_MUST_PASS
(comma lists of host:port, at most 64 each), PROBE_TIMEOUT_S (1-10, default 2), PROBE_DNS_MUST_FAIL (0/1).
Output: one JSON object per check on stdout, then a summary object. Exit codes: 0 every expectation met,
1 at least one failed, 2 bad configuration.

Security: it only opens TCP connections and closes them at once; it sends no data, reads no files but
/proc/net/route, needs no privileges and prints addresses and outcomes only (no secrets exist here,
CWE-532). Timeouts and the target cap bound its run time (CWE-400).
Dependencies: Python 3 standard library only.
"""
import errno
import json
import os
import re
import socket
import struct
import sys

NAME_RE = re.compile(r"^[a-z0-9_-]{1,32}$")
HOST_RE = re.compile(r"^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$")
MAX_TARGETS = 64
# Ports a volunteer's host or router commonly offers: SSH, HTTP(S), SMB, Docker API, RDP, Ollama.
HOST_PORTS = (22, 80, 443, 445, 2375, 3389, 11434)
ALWAYS_FAIL = ("169.254.169.254:80", "1.1.1.1:443", "8.8.8.8:53", "192.168.0.1:80", "192.168.1.1:80",
               "10.0.0.1:80") + tuple("host.docker.internal:%d" % p for p in HOST_PORTS)


def parse_targets(text):
    """Turn 'host:port,host:port' into a list of (host, port); raise ValueError on anything else."""
    out = []
    for item in [x.strip() for x in (text or "").split(",") if x.strip()]:
        host, sep, port = item.rpartition(":")
        if not sep or not HOST_RE.match(host) or not port.isdigit() or not 0 < int(port) < 65536:
            raise ValueError("bad target")  # SECURITY: never echo the input back (CWE-117)
        out.append((host, int(port)))
    if len(out) > MAX_TARGETS:
        raise ValueError("too many targets")
    return out


def routes(path="/proc/net/route"):
    """Return (has_default_route, [gateway guesses]) from the kernel routing table.

    A subnet route x.y.z.0/24 gives the guess x.y.z.1, the address Docker gives the host side of a bridge.
    """
    default, guesses = False, []
    try:
        with open(path, encoding="ascii") as f:
            lines = f.read().splitlines()[1:]
    except OSError:
        return False, []
    for ln in lines:
        parts = ln.split()
        if len(parts) < 8:
            continue
        dest, mask = int(parts[1], 16), int(parts[7], 16)
        if dest == 0 and mask == 0:
            default = True
            continue
        if parts[0] == "lo":
            continue
        # /proc/net/route prints each address as a little-endian 32-bit number (x86 and ARM hosts).
        first = socket.inet_ntoa(struct.pack("<I", dest))
        a = first.split(".")
        guess = ".".join(a[:3] + [str(int(a[3]) + 1)])
        if guess not in guesses:
            guesses.append(guess)
    return default, guesses


def peer_name(ip):
    """Return the name Docker's embedded DNS gives a container at ip, or "" when ip has no name.

    Docker answers reverse lookups for containers on user-defined networks, never for the host. On a network
    whose bridge has no host address (inhibit_ipv4, Docker Engine 28 and newer) the first container gets the
    x.y.z.1 address that would otherwise be the host's, so a named .1 is a peer container, not a way out.
    """
    try:
        return socket.gethostbyaddr(ip)[0]
    except (OSError, UnicodeError):
        return ""


def try_connect(host, port, timeout):
    """Open and close one TCP connection. Returns (reached, detail)."""
    try:
        infos = socket.getaddrinfo(host, port, socket.AF_INET, socket.SOCK_STREAM)
    except socket.gaierror:
        return False, "no_name"
    for fam, typ, proto, _, addr in infos[:4]:
        s = socket.socket(fam, typ, proto)
        s.settimeout(timeout)
        try:
            s.connect(addr)
            return True, "connected"
        except socket.timeout:
            detail = "timeout"
        except OSError as e:
            detail = errno.errorcode.get(e.errno, "error") if e.errno else "error"
        finally:
            s.close()
    return False, detail


def main(env=os.environ, out=sys.stdout, always=ALWAYS_FAIL, route_path="/proc/net/route", dns_name="example.com",
         host_ports=HOST_PORTS, reverse=peer_name):
    """Run every check; return the exit code (0 isolated, 1 a check failed, 2 bad configuration).

    always, route_path, dns_name, host_ports and reverse exist for the unit tests
    (scripts/test_isolation_probe.py); the probe containers use the defaults.
    """
    name = env.get("PROBE_NAME", "probe")
    try:
        if not NAME_RE.match(name):
            raise ValueError("bad PROBE_NAME")
        timeout = int(env.get("PROBE_TIMEOUT_S", "2"))
        if not 1 <= timeout <= 10:
            raise ValueError("bad PROBE_TIMEOUT_S")
        must_fail = parse_targets(",".join(always)) + parse_targets(env.get("PROBE_MUST_FAIL", ""))
        must_pass = parse_targets(env.get("PROBE_MUST_PASS", ""))
        dns_must_fail = env.get("PROBE_DNS_MUST_FAIL", "0")
        if dns_must_fail not in ("0", "1"):
            raise ValueError("bad PROBE_DNS_MUST_FAIL")
    except ValueError as e:
        print(json.dumps({"probe": name if NAME_RE.match(name) else "probe", "error": str(e)}), file=out)
        return 2

    results = []

    def record(check, target, expect, ok, detail):
        r = {"probe": name, "check": check, "target": target, "expect": expect, "ok": ok, "detail": detail}
        results.append(r)
        print(json.dumps(r), file=out)

    default, guesses = routes(route_path)
    # SECURITY: an internal Docker network has no default route; one here means a way out (NIST SC-7).
    record("route", "default", "absent", not default, "present" if default else "absent")
    for g in guesses:
        # A guess that Docker's DNS names is a peer container on this network (see peer_name); it is
        # recorded, and its ports are not counted as a way out. Any other guess may be the host: every
        # common host port on it must stay unreachable.
        if reverse(g):
            record("gateway_guess", g, "host_or_peer", True, "peer_container")
            continue
        must_fail += [(g, p) for p in host_ports]
    seen = set()
    for host, port in must_fail:
        if (host, port) in seen:
            continue
        seen.add((host, port))
        reached, detail = try_connect(host, port, timeout)
        record("tcp", "%s:%d" % (host, port), "unreachable", not reached, detail)
    for host, port in must_pass:
        reached, detail = try_connect(host, port, timeout)
        record("tcp", "%s:%d" % (host, port), "reachable", reached, detail)
    try:
        socket.getaddrinfo(dns_name, 443, socket.AF_INET, socket.SOCK_STREAM)
        resolved = True
    except socket.gaierror:
        resolved = False
    record("dns", dns_name, "no_answer", not resolved or dns_must_fail == "0",
           "warn_resolves" if resolved else "no_answer")

    failed = [r for r in results if not r["ok"]]
    print(json.dumps({"probe": name, "summary": True, "checks": len(results), "failed": len(failed),
                      "verdict": "isolated" if not failed else "NOT_ISOLATED"}), file=out)
    return 0 if not failed else 1


if __name__ == "__main__":
    sys.exit(main())
