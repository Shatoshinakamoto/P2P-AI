// File (copy of decentralized/protocol/src/, kept identical; the shared vectors test guards parity): src/protocol/keys.ts
// Purpose: gateway identity (Ed25519 via node:crypto), id derivation, sign and verify helpers.
// Security controls: NIST SC-13 / FIPS 186-5 Ed25519 from the platform crypto library, no custom crypto (CWE-327);
//   the gateway id is derived from the public key so an id cannot be claimed without the key (CWE-290).
import { createHash, createPrivateKey, createPublicKey, sign, verify, KeyObject } from "node:crypto";

const PKCS8 = Buffer.from("302e020100300506032b657004220420", "hex");
const SPKI = Buffer.from("302a300506032b6570032100", "hex");

/** Gateway id: first 40 hex chars of SHA-256(public key), the same derivation nodes already use for peer ids. */
export function gatewayIdOf(publicKey: Buffer): string {
  return createHash("sha256").update(publicKey).digest("hex").slice(0, 40);
}

export class GatewayKey {
  readonly publicKey: Buffer;
  readonly id: string;
  private key: KeyObject;
  /** @param seed 32-byte Ed25519 seed; the caller loads it from a 0600 file, never from source or logs (CWE-798). */
  constructor(seed: Buffer) {
    if (seed.length !== 32) throw new Error("seed must be 32 bytes");
    this.key = createPrivateKey({ key: Buffer.concat([PKCS8, seed]), format: "der", type: "pkcs8" });
    this.publicKey = Buffer.from(createPublicKey(this.key).export({ format: "der", type: "spki" })).subarray(-32);
    this.id = gatewayIdOf(this.publicKey);
  }
  sign(data: Buffer): Buffer { return sign(null, data, this.key); }
}

/** Verifies an Ed25519 signature; returns false (never throws) on any malformed input (fail closed). */
export function verifySig(publicKey: Buffer, data: Buffer, sig: Buffer): boolean {
  if (publicKey.length !== 32 || sig.length !== 64) return false;
  try {
    const k = createPublicKey({ key: Buffer.concat([SPKI, publicKey]), format: "der", type: "spki" });
    return verify(null, data, k, sig);
  } catch { return false; }
}

/** Strict base64: canonical encoding only (no whitespace, correct padding), so two encodings never map to one value. */
export function b64decode(s: string, len: number): Buffer | null {
  if (typeof s !== "string" || !/^[A-Za-z0-9+/]+={0,2}$/.test(s)) return null;
  const b = Buffer.from(s, "base64");
  if (b.length !== len || b.toString("base64") !== s) return null;
  return b;
}
