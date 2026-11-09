// File: decentralized/gateway/src/allow.ts
// Purpose: network allow-list for the operator routes added by this layer (DGW_ADMIN_ALLOW). Default: loopback only, as the
//   design asks ("loopback or allow-listed network only by default"). Applies to /v1/admin/overview*, /v1/admin/decentralized
//   and /v1/admin/recommendations*; it is IN ADDITION to the admin key, never instead of it (defence in depth, NIST AC-3, SC-7).
// Inputs: the TCP peer address of the request, the operator's list. Output: allowed or not. Fails closed on a bad address.
// Note: behind a reverse proxy the peer is the proxy, so list the proxy's address and let the proxy restrict clients.
import net from "node:net";

const LOOPBACK = ["127.0.0.0/8", "::1/128"];

export class AllowList {
  private list = new net.BlockList();
  constructor(entries: string[]) {
    for (const e of [...LOOPBACK, ...entries]) {
      const [addr, bits] = e.split("/");
      const fam = net.isIPv4(addr) ? "ipv4" : net.isIPv6(addr) ? "ipv6" : null;
      if (!fam) throw new Error("DGW_ADMIN_ALLOW entries must be IP addresses or CIDR ranges");
      if (bits === undefined) this.list.addAddress(addr, fam);
      else { const n = Number(bits); if (!Number.isInteger(n) || n < 0 || n > (fam === "ipv4" ? 32 : 128)) throw new Error("bad CIDR prefix in DGW_ADMIN_ALLOW"); this.list.addSubnet(addr, n, fam); }
    }
  }
  allows(peer: string | undefined): boolean {
    if (!peer) return false;
    const m = /^::ffff:(\d+\.\d+\.\d+\.\d+)$/i.exec(peer); const a = m ? m[1] : peer; // IPv4-mapped IPv6
    const fam = net.isIPv4(a) ? "ipv4" : net.isIPv6(a) ? "ipv6" : null;
    return fam !== null && this.list.check(a, fam);
  }
}
