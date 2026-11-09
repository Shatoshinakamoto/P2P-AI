/**
 * `ollama_url` network policy (NODE-SPEC section 10.1; conformance vectors `ollama_url`).
 *
 * Purpose: a node must only talk to its *own* provider Ollama. Without this policy a config value (or the
 * environment variable a container fills it from) could point the node at cloud metadata (169.254.169.254),
 * other host services or any internet host, and the node would send prompts there (SSRF, CWE-918).
 *
 * Inputs / trust boundaries: `ollama_url` + `ollama_allow_remote` from the operator config; resolver answers (DNS).
 * Outputs: `checkUrl` throws `PolicyError`; `addressAllowed` returns a boolean; `policyLookup` is a `net` lookup
 * function that only ever returns allowed addresses.
 *
 * Security controls:
 * - Own strict URL grammar instead of WHATWG `URL`, which silently rewrites `127.1`/`0x7f.0.0.1` to 127.0.0.1;
 *   all five node languages must accept exactly the same strings (CWE-20).
 * - Address classes blocked / local / remote; remote only with `ollama_allow_remote` *and* https. IPv4-mapped and
 *   NAT64 addresses are checked as the embedded IPv4 address (NIST SP 800-53 SC-7, OWASP SSRF prevention).
 * - `policyLookup` filters the resolver answer that the socket then connects to, so check and use see the same
 *   address (DNS rebinding / TOCTOU, CWE-367). IP literals skip lookup in Node; `checkUrl` covers those.
 *
 * Dependencies: Node.js standard library only (`node:net`, `node:dns`).
 */
import { isIPv4, isIPv6 } from "node:net";
import dns from "node:dns";

export class PolicyError extends Error {}

const BLOCKED_NAMES = new Set(["metadata", "metadata.google.internal", "metadata.goog", "instance-data", "instance-data.ec2.internal"]);

type Net = { bytes: number[]; prefix: number };
function v4(a: string, prefix: number): Net { return { bytes: a.split(".").map(Number), prefix }; }
function v6(a: string, prefix: number): Net { return { bytes: parseV6(a)!, prefix }; }

// SECURITY: always blocked, even with ollama_allow_remote (metadata / wire servers / non-unicast).
const BLOCKED4 = [v4("0.0.0.0", 8), v4("169.254.0.0", 16), v4("224.0.0.0", 4), v4("240.0.0.0", 4), v4("100.100.100.200", 32), v4("168.63.129.16", 32)];
const BLOCKED6 = [v6("::", 128), v6("fe80::", 10), v6("ff00::", 8), v6("fd00:ec2::254", 128)];
const LOCAL4 = [v4("127.0.0.0", 8), v4("10.0.0.0", 8), v4("172.16.0.0", 12), v4("192.168.0.0", 16)];
const LOCAL6 = [v6("::1", 128), v6("fc00::", 7)];

function inNet(b: number[], n: Net): boolean {
  if (b.length !== n.bytes.length) return false;
  let bits = n.prefix;
  for (let i = 0; i < b.length && bits > 0; i++, bits -= 8) {
    const mask = bits >= 8 ? 0xff : (0xff << (8 - bits)) & 0xff;
    if ((b[i] & mask) !== (n.bytes[i] & mask)) return false;
  }
  return true;
}

/** Parse an IPv6 text address into 16 bytes, or return null. Accepts an embedded dotted-quad tail. */
export function parseV6(s: string): number[] | null {
  if (!isIPv6(s) || s.includes("%")) return null;
  let text = s;
  const last = s.lastIndexOf(":");
  const quad = s.slice(last + 1);
  if (quad.includes(".")) {
    // Embedded dotted-quad tail (e.g. ::ffff:1.2.3.4): rewrite as two hex groups.
    if (!isIPv4(quad)) return null;
    const q = quad.split(".").map(Number);
    text = s.slice(0, last + 1) + ((q[0] << 8) | q[1]).toString(16) + ":" + ((q[2] << 8) | q[3]).toString(16);
  }
  const halves = text.split("::");
  if (halves.length > 2) return null;
  const head = halves[0] ? halves[0].split(":") : [];
  const tail = halves.length === 2 && halves[1] ? halves[1].split(":") : [];
  const groups = halves.length === 2 ? [...head, ...new Array(8 - head.length - tail.length).fill("0"), ...tail] : head;
  if (groups.length !== 8) return null;
  const out: number[] = [];
  for (const g of groups) { const n = parseInt(g, 16); out.push((n >> 8) & 0xff, n & 0xff); }
  return out;
}

/** Parse an IP string (v4 or v6) into 4 or 16 bytes, or null. */
function ipBytes(ip: string): number[] | null {
  if (isIPv4(ip)) return ip.split(".").map(Number);
  return parseV6(ip);
}

/** Classify an address as "blocked", "local" or "remote" (throws PolicyError for non-addresses). */
export function classify(ip: string): "blocked" | "local" | "remote" {
  let b = ipBytes(ip);
  if (!b) throw new PolicyError("not an IP address");
  if (b.length === 16) {
    const mapped = b.slice(0, 10).every((x) => x === 0) && b[10] === 0xff && b[11] === 0xff;
    const nat64 = b[0] === 0 && b[1] === 0x64 && b[2] === 0xff && b[3] === 0x9b && b.slice(4, 12).every((x) => x === 0);
    // SECURITY: unwrap embedded IPv4 so ::ffff:169.254.169.254 cannot bypass the IPv4 rules.
    if (mapped || nat64) b = b.slice(12);
  }
  const [blocked, local] = b.length === 4 ? [BLOCKED4, LOCAL4] : [BLOCKED6, LOCAL6];
  if (blocked.some((n) => inNet(b!, n))) return "blocked";
  if (local.some((n) => inNet(b!, n))) return "local";
  return "remote";
}

/** Connect-time rule (NODE-SPEC 10.1): local always; remote only with allowRemote and https; blocked never. */
export function addressAllowed(ip: string, scheme: string, allowRemote: boolean): boolean {
  let c: string;
  try { c = classify(ip); } catch { return false; } // SECURITY: fail closed
  if (c === "local") return true;
  return c === "remote" && allowRemote === true && scheme === "https";
}

function strictIPv4(h: string): boolean {
  const p = h.split(".");
  return p.length === 4 && p.every((x) => /^(0|[1-9][0-9]{0,2})$/.test(x) && Number(x) <= 255);
}

function validName(h: string): boolean {
  if (h.length < 1 || h.length > 253) return false;
  return h.split(".").every((l) => l.length >= 1 && l.length <= 63 && /^[a-z0-9_-]+$/.test(l) && !l.startsWith("-") && !l.endsWith("-"));
}

export interface ParsedUrl { scheme: "http" | "https"; host: string; port: number; literal: boolean }

/** Parse `ollama_url` with the NODE-SPEC 10.1 grammar; throws PolicyError on any deviation. */
export function parseUrl(url: unknown): ParsedUrl {
  if (typeof url !== "string") throw new PolicyError("ollama_url must be a string");
  let scheme: "http" | "https"; let rest: string;
  if (url.startsWith("http://")) { scheme = "http"; rest = url.slice(7); }
  else if (url.startsWith("https://")) { scheme = "https"; rest = url.slice(8); }
  else throw new PolicyError("ollama_url must start with http:// or https://");
  // SECURITY: no userinfo, query, fragment, escapes, whitespace or control/non-ASCII characters (CWE-20).
  for (const ch of rest) {
    const c = ch.codePointAt(0)!;
    if ("@?#%\\".includes(ch) || c <= 0x20 || c >= 0x7f) throw new PolicyError("ollama_url contains a forbidden character");
  }
  const slash = rest.indexOf("/");
  const authority = slash < 0 ? rest : rest.slice(0, slash);
  const path = slash < 0 ? "" : rest.slice(slash);
  if (path !== "" && path !== "/") throw new PolicyError("ollama_url must not have a path");
  let host: string; let portText: string | null = null; let literal = false;
  if (authority.startsWith("[")) {
    const end = authority.indexOf("]");
    if (end < 0) throw new PolicyError("ollama_url has an unterminated IPv6 literal");
    host = authority.slice(1, end).toLowerCase();
    const after = authority.slice(end + 1);
    if (after) { if (!after.startsWith(":")) throw new PolicyError("ollama_url has junk after the IPv6 literal"); portText = after.slice(1); }
    if (!parseV6(host)) throw new PolicyError("ollama_url has an invalid IPv6 literal");
    literal = true;
  } else {
    const colons = authority.split(":").length - 1;
    if (colons > 1) throw new PolicyError("ollama_url IPv6 hosts must use [brackets]");
    const i = authority.indexOf(":");
    host = (i < 0 ? authority : authority.slice(0, i)).toLowerCase();
    if (i >= 0) portText = authority.slice(i + 1);
    if (host.endsWith(".")) host = host.slice(0, -1);
    if (host.startsWith("0x") || /^[0-9.]+$/.test(host)) {
      // SECURITY: only strict dotted quads; 127.1 / 2130706433 / 0x7f.. / 010.. are ambiguous (CWE-20).
      if (!strictIPv4(host)) throw new PolicyError("ollama_url has an ambiguous numeric host");
      literal = true;
    } else if (!validName(host)) throw new PolicyError("ollama_url has an invalid host name");
  }
  let port = scheme === "https" ? 443 : 80;
  if (portText !== null) {
    if (!/^[0-9]{1,5}$/.test(portText) || Number(portText) < 1 || Number(portText) > 65535) throw new PolicyError("ollama_url has an invalid port");
    port = Number(portText);
  }
  return { scheme, host, port, literal };
}

/** Config-time check of `ollama_url` (NODE-SPEC 10.1). Throws PolicyError when not allowed. */
export function checkUrl(url: unknown, allowRemote: unknown): ParsedUrl {
  if (typeof allowRemote !== "boolean") throw new PolicyError("ollama_allow_remote must be true or false");
  const p = parseUrl(url);
  // SECURITY: well-known metadata names are refused before any DNS lookup.
  if (BLOCKED_NAMES.has(p.host)) throw new PolicyError("ollama_url points at a cloud metadata service");
  if (p.literal && !addressAllowed(p.host, p.scheme, allowRemote))
    throw new PolicyError("ollama_url address is not allowed (set ollama_allow_remote with https for a remote Ollama)");
  return p;
}

/**
 * Build a `net`/`http` `lookup` function that resolves with the system resolver and returns only addresses
 * allowed by the policy. Supports both callback shapes (`all: true` arrays and single address).
 * SECURITY: the socket connects to exactly the address list this function returns (CWE-918, CWE-367).
 */
export function policyLookup(scheme: string, allowRemote: boolean) {
  return (hostname: string, options: any, callback: any) => {
    if (typeof options === "function") { callback = options; options = {}; }
    const opts = typeof options === "number" ? { family: options } : { ...(options ?? {}) };
    dns.lookup(hostname, { ...opts, all: true }, (err: NodeJS.ErrnoException | null, addrs: dns.LookupAddress[]) => {
      if (err) return callback(err);
      const ok = addrs.filter((a) => addressAllowed(a.address, scheme, allowRemote));
      if (!ok.length) {
        const e: any = new PolicyError("ollama_url resolved only to addresses the node policy does not allow");
        e.code = "EPOLICY";
        return callback(e);
      }
      if (opts.all) return callback(null, ok);
      return callback(null, ok[0].address, ok[0].family);
    });
  };
}
