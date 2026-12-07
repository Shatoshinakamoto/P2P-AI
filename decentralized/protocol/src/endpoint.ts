// File: decentralized/protocol/src/endpoint.ts
// Purpose: validates an endpoint URL taken from an advertisement before any node or gateway connects to it.
// Security controls: CWE-918 (SSRF: no loopback, private, link-local or metadata addresses), CWE-319 (HTTPS only),
//   CWE-522 (no userinfo in URLs), CWE-601 (no fragments). validateEndpoint checks hostnames by form only; a
//   connecting party also checks the resolved address at connect time with connectLookup() below (DNS rebinding,
//   CWE-367): the gateway's directory, peer and advert clients and the TypeScript node's discovery client do.
// Dependencies: node:net (BlockList, isIP) and node:dns (system resolver) only.

import { BlockList, isIPv4, isIPv6, type LookupFunction } from "node:net";
import { lookup as dnsLookup, type LookupAddress, type LookupOptions } from "node:dns";

const PRIVATE_V4 = [
  [0, 0, 0, 0, 8], [10, 0, 0, 0, 8], [100, 64, 0, 0, 10], [127, 0, 0, 0, 8], [169, 254, 0, 0, 16],
  [172, 16, 0, 0, 12], [192, 0, 0, 0, 24], [192, 168, 0, 0, 16], [198, 18, 0, 0, 15], [224, 0, 0, 0, 4], [240, 0, 0, 0, 4],
];

function v4ToInt(h: string): number | null {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(h);
  if (!m) return null;
  const p = m.slice(1).map(Number);
  if (p.some((x) => x > 255)) return null;
  return ((p[0] << 24) | (p[1] << 16) | (p[2] << 8) | p[3]) >>> 0;
}

function isPrivateHost(host: string): boolean {
  const h = host.toLowerCase();
  if (h === "localhost" || h.endsWith(".localhost") || h.endsWith(".local") || h.endsWith(".internal")) return true;
  if (h.startsWith("[")) return true; // IPv6 literals are refused (fail closed); use a hostname
  const n = v4ToInt(h);
  if (n !== null) {
    return PRIVATE_V4.some(([a, b, c, d, bits]) => {
      const net = (((a << 24) | (b << 16) | (c << 8) | d) >>> 0);
      const mask = bits === 0 ? 0 : (0xffffffff << (32 - bits)) >>> 0;
      return ((n & mask) >>> 0) === ((net & mask) >>> 0);
    });
  }
  if (/^\d+$/.test(h.replace(/\./g, ""))) return true; // odd numeric forms (decimal, octal, short) are refused
  return false;
}

/**
 * A STUN server as an advert lists it (ADR-026 rendezvous-only adverts, 2026-12-07): `host:port`, the host a DNS name
 * or a public IPv4 address (the same private-host rules as endpoints, no IPv6 literal), the port 1-65535.
 * @param s candidate entry; @param allowPrivate INSECURE — DEV ONLY: allows private hosts for lab setups.
 * @returns true when the entry is acceptable. SECURITY: allow-list format (CWE-20); no private targets (CWE-918).
 */
export function validStunServer(s: unknown, allowPrivate = false): boolean {
  if (typeof s !== "string" || s.length === 0 || s.length > 260) return false;
  const m = /^([A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?):([0-9]{1,5})$/.exec(s);
  if (!m) return false;
  const port = Number(m[2]);
  if (!(port >= 1 && port <= 65535)) return false;
  return allowPrivate || !isPrivateHost(m[1]);
}

/**
 * @param url candidate endpoint; @param allowPrivate INSECURE — DEV ONLY: lets lab setups use loopback and plain http.
 * @returns the normalised URL string, or null when it is not acceptable.
 */
export function validateEndpoint(url: unknown, allowPrivate = false): string | null {
  if (typeof url !== "string" || url.length === 0 || url.length > 256) return null;
  let u: URL;
  try { u = new URL(url); } catch { return null; }
  if (u.username || u.password || u.hash) return null;
  if (u.protocol !== "https:" && !(allowPrivate && u.protocol === "http:")) return null;
  if (!allowPrivate && isPrivateHost(u.hostname)) return null;
  return u.toString();
}

// ---- connect-time check (DNS rebinding)
// A hostname that passed validateEndpoint can still resolve to a private address, or to a public one first and a
// private one later (DNS rebinding). connectLookup() is a `net`/`http` lookup function: the socket connects only to
// addresses it returns, and it returns only public ones, so the check and the connect see the same address
// (CWE-918, CWE-367, NIST SC-7). Pass it with `agent: false` (or an agent of its own) so a pooled socket made
// without the check is never reused.

const BLOCKED = new BlockList();
for (const [a, b, c, d, bits] of PRIVATE_V4) BLOCKED.addSubnet(`${a}.${b}.${c}.${d}`, bits, "ipv4");
// IPv6: unspecified, loopback, unique-local, link-local, multicast, documentation, NAT64, 6to4 and Teredo prefixes,
// which can all lead to a local or internal host (IPv4-mapped addresses are checked as IPv4 below).
for (const [a, bits] of [["::", 128], ["::1", 128], ["fc00::", 7], ["fe80::", 10], ["ff00::", 8], ["2001:db8::", 32],
  ["64:ff9b::", 96], ["64:ff9b:1::", 48], ["2002::", 16], ["2001::", 32], ["100::", 64]] as const) BLOCKED.addSubnet(a, bits, "ipv6");

/** @returns true for a resolved address an endpoint connection must never reach; anything that is not an IP is refused. */
export function addressBlocked(ip: string): boolean {
  const mapped = /^::ffff:(\d+\.\d+\.\d+\.\d+)$/i.exec(ip);
  const addr = mapped ? mapped[1] : ip;
  const fam = isIPv4(addr) ? "ipv4" : isIPv6(addr) ? "ipv6" : null;
  return fam === null || BLOCKED.check(addr, fam); // SECURITY: fail closed on odd forms (CWE-918)
}

/**
 * A lookup function that resolves with the system resolver and fails when any returned address is blocked.
 * @param allowPrivate INSECURE — DEV ONLY: skips the check for lab setups (the same flag validateEndpoint takes).
 * @returns a function for the `lookup` option of http(s).request, net.connect or tls.connect.
 */
export function connectLookup(allowPrivate = false): LookupFunction {
  return (host, opts, cb) => dnsLookup(host, opts as LookupOptions, (err: NodeJS.ErrnoException | null, address: string | LookupAddress[], family?: number) => {
    if (err) return (cb as any)(err);
    const list = Array.isArray(address) ? address : [{ address, family: family ?? 0 }];
    // SECURITY: one blocked address refuses the whole answer, so a mixed public+private reply cannot be raced (CWE-367).
    if (!allowPrivate && (list.length === 0 || list.some((a) => addressBlocked(a.address)))) {
      const e = new Error("address not allowed") as NodeJS.ErrnoException; e.code = "EADDRNOTALLOWED";
      return (cb as any)(e);
    }
    (cb as any)(null, address, family);
  });
}
