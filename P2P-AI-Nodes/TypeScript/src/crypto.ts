// Identity, signing and signed-envelope verification (NODE-SPEC sections 2, 3, 3.1).
// SECURITY: node:crypto Ed25519 only (CWE-327); verification fails closed in fixed order; bounded replay cache.
import { createHash, createPrivateKey, createPublicKey, sign, verify } from "node:crypto";
import { loadOrCreateSeed } from "./keyfile.js";

const PKCS8 = Buffer.from("302e020100300506032b657004220420", "hex");
const SPKI = Buffer.from("302a300506032b6570032100", "hex");
export const MAX_TTL = 300;
export const MAX_SKEW = 30;

export class Identity {
  readonly publicKey: Buffer;
  readonly peerId: string;
  private key;
  constructor(seed: Buffer) {
    if (seed.length !== 32) throw new Error("identity key must be 32 bytes");
    this.key = createPrivateKey({ key: Buffer.concat([PKCS8, seed]), format: "der", type: "pkcs8" });
    this.publicKey = Buffer.from(createPublicKey(this.key).export({ format: "der", type: "spki" })).subarray(-32);
    this.peerId = createHash("sha256").update(this.publicKey).digest("hex").slice(0, 40);
  }
  sign(data: Buffer): Buffer { return sign(null, data, this.key); }
  /**
   * Loads the identity from identity_key_file, or creates a new one there.
   * @throws KeyFileError on an unsafe, malformed or unreadable key file.
   * SECURITY: every file check (owner-only permissions or DACL, no links, size, content) is in keyfile.ts
   * (NODE-SPEC 2.1; CWE-732, CWE-59, CWE-367).
   */
  static loadOrCreate(file: string): Identity {
    const seed = loadOrCreateSeed(file);
    try { return new Identity(seed); } finally { seed.fill(0); }
  }
}

export function authBytes(cn: Buffer, sn: Buffer, gatewayId: string): Buffer {
  return Buffer.concat([Buffer.from("P2PNODE-AUTH-V1"), cn, sn, Buffer.from(gatewayId)]);
}

export function envelopeBytes(gatewayId: string, issued: number, expires: number, nonce: Buffer, payload: Buffer): Buffer {
  const g = Buffer.from(gatewayId);
  const h = Buffer.alloc(2); h.writeUInt16BE(g.length);
  const t = Buffer.alloc(16); t.writeBigInt64BE(BigInt(issued), 0); t.writeBigInt64BE(BigInt(expires), 8);
  const n = Buffer.alloc(2); n.writeUInt16BE(nonce.length);
  return Buffer.concat([Buffer.from("P2PNODE-CMD-V1"), h, g, t, n, nonce, payload]);
}

export function verifySignature(pub: Buffer, msg: Buffer, sig: Buffer): boolean {
  try {
    if (pub.length !== 32 || sig.length !== 64) return false;
    return verify(null, msg, createPublicKey({ key: Buffer.concat([SPKI, pub]), format: "der", type: "spki" }), sig);
  } catch { return false; }
}

export class EnvelopeError extends Error { constructor(public code: string) { super(code); } }

const isHex = (s: any) => typeof s === "string" && s.length % 2 === 0 && /^[0-9a-f]*$/i.test(s);

export class EnvelopeVerifier {
  private seen = new Map<string, true>();
  constructor(private gatewayId: string, private pub: Buffer, private cacheSize = 4096) {}
  verify(env: any, now = Math.floor(Date.now() / 1000)): any {
    let issued: number, expires: number, nonce: Buffer, sig: Buffer, payload: Buffer, gid: string;
    try {
      gid = env.gateway_id; issued = Number(env.issued_at_unix); expires = Number(env.expires_at_unix);
      if (typeof gid !== "string" || !Number.isInteger(issued) || !Number.isInteger(expires)) throw 0;
      if (!isHex(env.nonce_hex) || !isHex(env.signature_hex) || typeof env.payload_b64 !== "string") throw 0;
      nonce = Buffer.from(env.nonce_hex, "hex"); sig = Buffer.from(env.signature_hex, "hex");
      if (!/^[A-Za-z0-9+/]*={0,2}$/.test(env.payload_b64)) throw 0;
      payload = Buffer.from(env.payload_b64, "base64");
    } catch { throw new EnvelopeError("invalid_argument"); }
    if (gid !== this.gatewayId) throw new EnvelopeError("untrusted_gateway");
    if (expires - issued > MAX_TTL || expires <= issued) throw new EnvelopeError("ttl_too_long");
    if (issued > now + MAX_SKEW) throw new EnvelopeError("from_future");
    if (now >= expires) throw new EnvelopeError("expired");
    if (nonce.length < 8 || !verifySignature(this.pub, envelopeBytes(gid, issued, expires, nonce, payload), sig)) throw new EnvelopeError("bad_signature");
    if (this.seen.has(env.nonce_hex)) throw new EnvelopeError("replay");
    this.seen.set(env.nonce_hex, true);
    while (this.seen.size > this.cacheSize) this.seen.delete(this.seen.keys().next().value as string);
    let cmd: any;
    try { cmd = JSON.parse(payload.toString("utf8")); } catch { throw new EnvelopeError("invalid_argument"); }
    if (cmd === null || typeof cmd !== "object" || Array.isArray(cmd)) throw new EnvelopeError("invalid_argument");
    return cmd;
  }
}
