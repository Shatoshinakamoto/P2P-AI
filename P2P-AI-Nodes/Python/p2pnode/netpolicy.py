"""``ollama_url`` network policy (NODE-SPEC section 10.1; conformance vectors ``ollama_url``).

Purpose: a node must only talk to its *own* provider Ollama. Without this policy a node config (or an environment
variable that fills it in a container) could point the node at cloud metadata (169.254.169.254), at the host's other
services, or at an arbitrary internet host, and the node would then send prompts there and trust the answers
(server-side request forgery, CWE-918).

Inputs: the ``ollama_url`` string and ``ollama_allow_remote`` flag from the operator's config (trust boundary: config
file / environment), and the addresses the OS resolver returns for the host (trust boundary: DNS).
Outputs: ``check_url`` raises ``PolicyError``; ``address_allowed`` returns a bool.

Security controls:
- Own strict URL grammar instead of ``urllib.parse`` so all five languages accept exactly the same strings and odd
  forms (``127.1``, ``0x7f.0.0.1``, userinfo, ``%``-escapes) can never be read differently by two parsers (CWE-20).
- Address classes: blocked always (link-local/metadata, unspecified, multicast, reserved), local (loopback, RFC 1918,
  ULA), remote (everything else, only with ``ollama_allow_remote`` *and* https). IPv4-mapped and NAT64 addresses are
  checked as their embedded IPv4 address (NIST SP 800-53 SC-7 boundary protection, OWASP SSRF prevention).
- ``connect_checked`` resolves once, checks every address and connects only to an address that passed, so a DNS
  answer that changes between check and use cannot redirect the node (DNS rebinding / TOCTOU, CWE-367).

Dependencies: Python standard library only (``ipaddress``, ``socket``).
"""
import ipaddress
import socket

BLOCKED_NAMES = frozenset({"metadata", "metadata.google.internal", "metadata.goog", "instance-data",
                           "instance-data.ec2.internal"})

# SECURITY: always-blocked ranges, even with ollama_allow_remote (cloud metadata / wire servers, CWE-918).
_BLOCKED = [ipaddress.ip_network(n) for n in (
    "0.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "240.0.0.0/4", "100.100.100.200/32", "168.63.129.16/32",
    "::/128", "fe80::/10", "ff00::/8", "fd00:ec2::254/128")]
# Local ranges: loopback, RFC 1918 private, IPv6 unique-local (Docker networks, host.docker.internal).
_LOCAL = [ipaddress.ip_network(n) for n in (
    "127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128", "fc00::/7")]
_NAT64 = ipaddress.ip_network("64:ff9b::/96")

_NAME_CHARS = frozenset("abcdefghijklmnopqrstuvwxyz0123456789_-")
_FORBIDDEN = frozenset("@?#%\\")


class PolicyError(ValueError):
    """The ollama_url (or a resolved address) is not allowed by NODE-SPEC section 10.1."""


def classify(ip):
    """Return ``"blocked"``, ``"local"`` or ``"remote"`` for an IP address string or ``ipaddress`` object.

    IPv4-mapped (``::ffff:a.b.c.d``) and NAT64 (``64:ff9b::a.b.c.d``) are classified as the embedded IPv4 address.
    Raises ``ValueError`` when ``ip`` is not an IP address.
    """
    a = ipaddress.ip_address(ip) if not isinstance(ip, (ipaddress.IPv4Address, ipaddress.IPv6Address)) else ip
    if isinstance(a, ipaddress.IPv6Address):
        # SECURITY: unwrap embedded IPv4 so ::ffff:169.254.169.254 cannot bypass the IPv4 rules.
        if a.ipv4_mapped is not None:
            a = a.ipv4_mapped
        elif a in _NAT64:
            a = ipaddress.IPv4Address(a.packed[12:])
    if any(a in n for n in _BLOCKED if n.version == a.version):
        return "blocked"
    if any(a in n for n in _LOCAL if n.version == a.version):
        return "local"
    return "remote"


def address_allowed(ip, scheme, allow_remote):
    """Connect-time rule: may the node open a connection to ``ip`` for an ``ollama_url`` with ``scheme``?

    :param ip: resolved address (string or ipaddress object).
    :param scheme: ``"http"`` or ``"https"``.
    :param allow_remote: config ``ollama_allow_remote``.
    :returns: True for local addresses; True for remote ones only with allow_remote and https; False otherwise.
    """
    try:
        c = classify(ip)
    except ValueError:
        return False  # SECURITY: fail closed on anything that is not an address
    if c == "local":
        return True
    # SECURITY: remote only when explicitly allowed and encrypted (no clear-text prompts across the internet).
    return c == "remote" and bool(allow_remote) and scheme == "https"


def _strict_ipv4(host):
    parts = host.split(".")
    if len(parts) != 4:
        return None
    for p in parts:
        if not p.isdigit() or not p.isascii() or (len(p) > 1 and p[0] == "0") or int(p) > 255:
            return None
    return ipaddress.IPv4Address(host)


def _valid_name(host):
    if not 1 <= len(host) <= 253:
        return False
    for label in host.split("."):
        if not 1 <= len(label) <= 63 or label[0] == "-" or label[-1] == "-":
            return False
        if any(ch not in _NAME_CHARS for ch in label):
            return False
    return True


def parse_url(url):
    """Parse ``ollama_url`` with the NODE-SPEC 10.1 grammar.

    :returns: ``(scheme, host, port, ip)`` where ``host`` is lower-case without a trailing dot, ``port`` an int,
              and ``ip`` an ``ipaddress`` object for literal addresses or ``None`` for names.
    :raises PolicyError: on any deviation from the grammar.
    """
    if not isinstance(url, str):
        raise PolicyError("ollama_url must be a string")
    if url.startswith("http://"):
        scheme, rest = "http", url[7:]
    elif url.startswith("https://"):
        scheme, rest = "https", url[8:]
    else:
        raise PolicyError("ollama_url must start with http:// or https://")
    # SECURITY: no userinfo, query, fragment, escapes, whitespace or control characters (CWE-20).
    if any(ch in _FORBIDDEN or ord(ch) <= 0x20 or ord(ch) >= 0x7F for ch in rest):
        raise PolicyError("ollama_url contains a forbidden character")
    slash = rest.find("/")
    authority, path = (rest, "") if slash < 0 else (rest[:slash], rest[slash:])
    if path not in ("", "/"):
        raise PolicyError("ollama_url must not have a path")
    port_text = None
    if authority.startswith("["):
        end = authority.find("]")
        if end < 0:
            raise PolicyError("ollama_url has an unterminated IPv6 literal")
        host, after = authority[1:end], authority[end + 1:]
        if after:
            if not after.startswith(":"):
                raise PolicyError("ollama_url has junk after the IPv6 literal")
            port_text = after[1:]
        try:
            ip = ipaddress.IPv6Address(host)
        except ValueError as e:
            raise PolicyError("ollama_url has an invalid IPv6 literal") from e
        host = host.lower()
    else:
        if authority.count(":") > 1:
            raise PolicyError("ollama_url IPv6 hosts must use [brackets]")
        host, sep, port_text = authority.partition(":")
        if not sep:
            port_text = None
        host = host.lower()
        if host.endswith("."):
            host = host[:-1]
        ip = None
        if host.startswith("0x") or (host and all(ch.isdigit() or ch == "." for ch in host)):
            # SECURITY: only strict dotted quads; 127.1 / 2130706433 / 0x7f.. / 010.. are ambiguous (CWE-20).
            ip = _strict_ipv4(host)
            if ip is None:
                raise PolicyError("ollama_url has an ambiguous numeric host")
        elif not _valid_name(host):
            raise PolicyError("ollama_url has an invalid host name")
    if port_text is None:
        port = 443 if scheme == "https" else 80
    else:
        if not (1 <= len(port_text) <= 5 and port_text.isdigit() and port_text.isascii()) or not 1 <= int(port_text) <= 65535:
            raise PolicyError("ollama_url has an invalid port")
        port = int(port_text)
    return scheme, host, port, ip


def check_url(url, allow_remote):
    """Config-time check of ``ollama_url`` (NODE-SPEC 10.1). Raises ``PolicyError`` when it is not allowed."""
    if not isinstance(allow_remote, bool):
        raise PolicyError("ollama_allow_remote must be true or false")
    scheme, host, _port, ip = parse_url(url)
    # SECURITY: well-known metadata names are refused before any DNS lookup.
    if host in BLOCKED_NAMES:
        raise PolicyError("ollama_url points at a cloud metadata service")
    if ip is not None and not address_allowed(ip, scheme, allow_remote):
        raise PolicyError("ollama_url address is not allowed (set ollama_allow_remote with https for a remote Ollama)")
    return scheme, host


def connect_checked(host, port, scheme, allow_remote, timeout):
    """Resolve ``host``, then open a TCP connection to the first address that passes ``address_allowed``.

    :raises PolicyError: when no resolved address is allowed. ``OSError`` for network failures.
    SECURITY: the check and the connect use the same resolved address (no DNS rebinding window, CWE-367).
    """
    infos = socket.getaddrinfo(host, port, type=socket.SOCK_STREAM)
    last = None
    allowed_any = False
    for family, socktype, proto, _canon, sa in infos:
        if not address_allowed(sa[0].split("%", 1)[0], scheme, allow_remote):
            continue
        allowed_any = True
        s = socket.socket(family, socktype, proto)
        try:
            s.settimeout(timeout)
            s.connect(sa)
            return s
        except OSError as e:
            s.close()
            last = e
    if not allowed_any:
        raise PolicyError("ollama_url resolved only to addresses the node policy does not allow")
    raise last or OSError("connect failed")
