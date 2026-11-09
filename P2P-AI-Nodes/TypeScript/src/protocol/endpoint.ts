// File (copy of decentralized/protocol/src/, kept identical; the shared vectors test guards parity): src/protocol/endpoint.ts
// Purpose: validates an endpoint URL taken from an advertisement before any node or gateway connects to it.
// Security controls: CWE-918 (SSRF: no loopback, private, link-local or metadata addresses), CWE-319 (HTTPS only),
//   CWE-522 (no userinfo in URLs), CWE-601 (no fragments). Hostnames are checked here only by form; a connecting
//   party MUST also check the resolved address at connect time. TODO(security): DNS-rebinding check in the clients.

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
