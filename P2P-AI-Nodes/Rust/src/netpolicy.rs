//! `ollama_url` network policy (NODE-SPEC section 10.1; conformance vectors `ollama_url`).
//!
//! Purpose: a node must only talk to its own provider Ollama. Without this policy a config value (or the
//! environment variable a container fills it from) could point the node at cloud metadata (169.254.169.254),
//! other host services or any internet host, and the node would send prompts there (SSRF, CWE-918).
//!
//! Inputs / trust boundaries: `ollama_url` + `ollama_allow_remote` from the operator config; resolver answers.
//! Outputs: [`check_url`] returns an error string; [`address_allowed`] a bool; [`PolicyResolver`] is a ureq
//! resolver that only returns allowed addresses.
//!
//! Security controls:
//! - Own strict URL grammar (not a URL crate) so all five node languages accept exactly the same strings;
//!   `127.1`, `0x7f.0.0.1`, userinfo and %-escapes are refused (CWE-20).
//! - Address classes blocked / local / remote; remote only with `ollama_allow_remote` *and* https. IPv4-mapped
//!   and NAT64 addresses are checked as their embedded IPv4 address (NIST SP 800-53 SC-7, OWASP SSRF prevention).
//! - [`PolicyResolver`] filters the exact address list ureq connects to (DNS rebinding / TOCTOU, CWE-367).
//!
//! Dependencies: std only (plus the existing `ureq` crate for the `Resolver` trait).
use std::io;
use std::net::{IpAddr, Ipv4Addr, Ipv6Addr, SocketAddr, ToSocketAddrs};

const BLOCKED_NAMES: [&str; 5] = [
    "metadata",
    "metadata.google.internal",
    "metadata.goog",
    "instance-data",
    "instance-data.ec2.internal",
];

fn in4(a: Ipv4Addr, net: [u8; 4], prefix: u32) -> bool {
    let mask = if prefix == 0 {
        0
    } else {
        u32::MAX << (32 - prefix)
    };
    (u32::from(a) & mask) == (u32::from(Ipv4Addr::from(net)) & mask)
}

fn in6(a: Ipv6Addr, net: &str, prefix: u32) -> bool {
    let n: Ipv6Addr = net.parse().expect("static prefix");
    let mask = if prefix == 0 {
        0
    } else {
        u128::MAX << (128 - prefix)
    };
    (u128::from(a) & mask) == (u128::from(n) & mask)
}

/// Address class: `"blocked"`, `"local"` or `"remote"`.
pub fn classify(ip: IpAddr) -> &'static str {
    let ip = match ip {
        IpAddr::V6(a) => {
            let o = a.octets();
            let mapped = o[..10].iter().all(|x| *x == 0) && o[10] == 0xff && o[11] == 0xff;
            // SECURITY: unwrap embedded IPv4 so ::ffff:169.254.169.254 / NAT64 cannot bypass the IPv4 rules.
            if mapped || in6(a, "64:ff9b::", 96) {
                IpAddr::V4(Ipv4Addr::new(o[12], o[13], o[14], o[15]))
            } else {
                IpAddr::V6(a)
            }
        }
        v4 => v4,
    };
    match ip {
        IpAddr::V4(a) => {
            // SECURITY: always blocked, even with ollama_allow_remote (metadata / wire servers / non-unicast).
            let blocked = in4(a, [0, 0, 0, 0], 8)
                || in4(a, [169, 254, 0, 0], 16)
                || in4(a, [224, 0, 0, 0], 4)
                || in4(a, [240, 0, 0, 0], 4)
                || in4(a, [100, 100, 100, 200], 32)
                || in4(a, [168, 63, 129, 16], 32);
            if blocked {
                return "blocked";
            }
            let local = in4(a, [127, 0, 0, 0], 8)
                || in4(a, [10, 0, 0, 0], 8)
                || in4(a, [172, 16, 0, 0], 12)
                || in4(a, [192, 168, 0, 0], 16);
            if local {
                "local"
            } else {
                "remote"
            }
        }
        IpAddr::V6(a) => {
            if in6(a, "::", 128)
                || in6(a, "fe80::", 10)
                || in6(a, "ff00::", 8)
                || in6(a, "fd00:ec2::254", 128)
            {
                return "blocked";
            }
            if in6(a, "::1", 128) || in6(a, "fc00::", 7) {
                "local"
            } else {
                "remote"
            }
        }
    }
}

/// Connect-time rule: local always; remote only with `allow_remote` and https; never blocked.
pub fn address_allowed(ip: IpAddr, scheme: &str, allow_remote: bool) -> bool {
    match classify(ip) {
        "local" => true,
        // SECURITY: no clear-text prompts across the internet.
        "remote" => allow_remote && scheme == "https",
        _ => false,
    }
}

fn strict_ipv4(h: &str) -> Option<Ipv4Addr> {
    let parts: Vec<&str> = h.split('.').collect();
    if parts.len() != 4 {
        return None;
    }
    let mut b = [0u8; 4];
    for (i, p) in parts.iter().enumerate() {
        if p.is_empty()
            || p.len() > 3
            || (p.len() > 1 && p.starts_with('0'))
            || !p.bytes().all(|c| c.is_ascii_digit())
        {
            return None;
        }
        let n: u32 = p.parse().ok()?;
        if n > 255 {
            return None;
        }
        b[i] = n as u8;
    }
    Some(Ipv4Addr::from(b))
}

fn valid_name(h: &str) -> bool {
    (1..=253).contains(&h.len())
        && h.split('.').all(|l| {
            (1..=63).contains(&l.len())
                && !l.starts_with('-')
                && !l.ends_with('-')
                && l.bytes()
                    .all(|c| c.is_ascii_lowercase() || c.is_ascii_digit() || c == b'_' || c == b'-')
        })
}

/// Result of the NODE-SPEC 10.1 grammar.
#[derive(Debug, Clone)]
pub struct ParsedUrl {
    pub scheme: &'static str,
    pub host: String,
    pub port: u16,
    pub addr: Option<IpAddr>,
}

/// Parses `ollama_url` with the NODE-SPEC 10.1 grammar. Errors are short, operator-facing strings.
pub fn parse_url(u: &str) -> Result<ParsedUrl, String> {
    let (scheme, rest) = if let Some(r) = u.strip_prefix("http://") {
        ("http", r)
    } else if let Some(r) = u.strip_prefix("https://") {
        ("https", r)
    } else {
        return Err("ollama_url must start with http:// or https://".into());
    };
    // SECURITY: no userinfo, query, fragment, escapes, whitespace or control/non-ASCII bytes (CWE-20).
    if rest
        .bytes()
        .any(|c| b"@?#%\\".contains(&c) || c <= 0x20 || c >= 0x7f)
    {
        return Err("ollama_url contains a forbidden character".into());
    }
    let (authority, path) = match rest.find('/') {
        Some(i) => (&rest[..i], &rest[i..]),
        None => (rest, ""),
    };
    if !(path.is_empty() || path == "/") {
        return Err("ollama_url must not have a path".into());
    }
    let mut port_text: Option<&str> = None;
    let host: String;
    let mut addr: Option<IpAddr> = None;
    if let Some(inner) = authority.strip_prefix('[') {
        let end = inner
            .find(']')
            .ok_or("ollama_url has an unterminated IPv6 literal")?;
        host = inner[..end].to_ascii_lowercase();
        let after = &inner[end + 1..];
        if !after.is_empty() {
            port_text = Some(
                after
                    .strip_prefix(':')
                    .ok_or("ollama_url has junk after the IPv6 literal")?,
            );
        }
        let a: Ipv6Addr = host
            .parse()
            .map_err(|_| "ollama_url has an invalid IPv6 literal".to_string())?;
        addr = Some(IpAddr::V6(a));
    } else {
        if authority.matches(':').count() > 1 {
            return Err("ollama_url IPv6 hosts must use [brackets]".into());
        }
        let h = match authority.find(':') {
            Some(i) => {
                port_text = Some(&authority[i + 1..]);
                &authority[..i]
            }
            None => authority,
        };
        let h = h.to_ascii_lowercase();
        host = h.strip_suffix('.').unwrap_or(&h).to_string();
        if host.starts_with("0x")
            || (!host.is_empty() && host.bytes().all(|c| c.is_ascii_digit() || c == b'.'))
        {
            // SECURITY: only strict dotted quads; 127.1 / 2130706433 / 0x7f.. / 010.. are ambiguous (CWE-20).
            addr = Some(IpAddr::V4(
                strict_ipv4(&host).ok_or("ollama_url has an ambiguous numeric host")?,
            ));
        } else if !valid_name(&host) {
            return Err("ollama_url has an invalid host name".into());
        }
    }
    let port = match port_text {
        None => {
            if scheme == "https" {
                443
            } else {
                80
            }
        }
        Some(t) => {
            if !(1..=5).contains(&t.len()) || !t.bytes().all(|c| c.is_ascii_digit()) {
                return Err("ollama_url has an invalid port".into());
            }
            let n: u32 = t
                .parse()
                .map_err(|_| "ollama_url has an invalid port".to_string())?;
            if !(1..=65535).contains(&n) {
                return Err("ollama_url has an invalid port".into());
            }
            n as u16
        }
    };
    Ok(ParsedUrl {
        scheme,
        host,
        port,
        addr,
    })
}

/// Config-time check of `ollama_url` (NODE-SPEC 10.1).
pub fn check_url(u: &str, allow_remote: bool) -> Result<ParsedUrl, String> {
    let p = parse_url(u)?;
    // SECURITY: well-known metadata names are refused before any DNS lookup.
    if BLOCKED_NAMES.contains(&p.host.as_str()) {
        return Err("ollama_url points at a cloud metadata service".into());
    }
    if let Some(a) = p.addr {
        if !address_allowed(a, p.scheme, allow_remote) {
            return Err("ollama_url address is not allowed (set ollama_allow_remote with https for a remote Ollama)".into());
        }
    }
    Ok(p)
}

/// Filters resolved addresses through the policy; errors when none pass.
pub fn filter_addrs(
    addrs: Vec<SocketAddr>,
    scheme: &str,
    allow_remote: bool,
) -> io::Result<Vec<SocketAddr>> {
    let ok: Vec<SocketAddr> = addrs
        .into_iter()
        .filter(|a| address_allowed(a.ip(), scheme, allow_remote))
        .collect();
    if ok.is_empty() {
        return Err(io::Error::new(
            io::ErrorKind::PermissionDenied,
            POLICY_REFUSED,
        ));
    }
    Ok(ok)
}

/// The error text of a lookup whose every address the policy refused. `crate::http` matches it, so such a refusal
/// (a configuration or DNS rebinding problem) is reported as itself and never counts as an unreachable backend.
pub const POLICY_REFUSED: &str =
    "ollama_url resolved only to addresses the node policy does not allow";

/// ureq resolver that applies the policy to every lookup.
/// SECURITY: ureq connects only to the addresses returned here (CWE-918, CWE-367).
pub struct PolicyResolver {
    pub scheme: &'static str,
    pub allow_remote: bool,
}

impl ureq::Resolver for PolicyResolver {
    fn resolve(&self, netloc: &str) -> io::Result<Vec<SocketAddr>> {
        filter_addrs(
            netloc.to_socket_addrs()?.collect(),
            self.scheme,
            self.allow_remote,
        )
    }
}
