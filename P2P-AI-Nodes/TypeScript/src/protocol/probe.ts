// File (copy of decentralized/protocol/src/, kept identical; the shared vectors test guards parity): src/protocol/probe.ts
// Purpose: the signed latency probe (design section 3.4). The node sends a fresh nonce; the gateway answers with a
//   signature over it. The node times the round trip itself, so a gateway cannot fake latency, and a replayed
//   or other-key answer fails verification.
// Security controls: CWE-294 (fresh nonce), CWE-345 (signature), CWE-400 (tiny work per probe, nonce length cap).
import { randomBytes } from "node:crypto";
import { GatewayKey, verifySig, b64decode } from "./keys.js";

const PREFIX = "P2PPROBE-V1\n";

export interface ProbeReply { gateway_id: string; nonce: string; ts: number; sig: string }

/** Client side: a fresh 16-byte nonce as lowercase hex (CSPRNG, CWE-338). */
export function newNonce(): string { return randomBytes(16).toString("hex"); }

/** Server side: validates the nonce form (32 hex chars exactly) and signs it. @returns null for a bad nonce. */
export function answerProbe(key: GatewayKey, nonce: string, nowSeconds: number): ProbeReply | null {
  if (!/^[0-9a-f]{32}$/.test(nonce)) return null;
  const sig = key.sign(Buffer.from(`${PREFIX}${nonce}\n${nowSeconds}\n${key.id}`));
  return { gateway_id: key.id, nonce, ts: nowSeconds, sig: sig.toString("base64") };
}

/**
 * Client side: true only if the reply echoes the expected nonce, names the expected gateway and verifies under the
 * advertised key. @param nowSeconds the client's clock; ts must be within skewSeconds (default 120).
 */
export function verifyProbe(reply: unknown, expectedNonce: string, advertisedKey: Buffer, expectedId: string, nowSeconds: number, skewSeconds = 120): boolean {
  if (!reply || typeof reply !== "object") return false;
  const r = reply as Partial<ProbeReply>;
  if (r.nonce !== expectedNonce || r.gateway_id !== expectedId || typeof r.ts !== "number" || !Number.isSafeInteger(r.ts)) return false;
  if (Math.abs(nowSeconds - r.ts) > skewSeconds) return false;
  const sig = typeof r.sig === "string" ? b64decode(r.sig, 64) : null;
  return !!sig && verifySig(advertisedKey, Buffer.from(`${PREFIX}${r.nonce}\n${r.ts}\n${r.gateway_id}`), sig);
}
