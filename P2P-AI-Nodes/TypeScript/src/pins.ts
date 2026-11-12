// pins.ts — gateway certificate pins with backups (NODE-SPEC section 10, `tls.pin_sha256`).
//
// Inputs: the config string `tls.pin_sha256`: empty (no pin), or 1 to MAX_PINS SHA-256 digests of the leaf
// certificate DER (64 hex characters, colons allowed) separated by commas. A second pin is a backup, so the next
// gateway certificate can be pinned before the gateway switches to it and a rotation needs no node change then.
// Outputs: lowercase hex digests; `pinMatches` compares a presented leaf against them.
// Security controls: strict format and bounded count, a bad entry is a start-up error (fail closed, CWE-295, CWE-20);
// constant-time comparison per pin (CWE-208). The pin is checked in addition to the chain, never instead (http.ts).
// Dependencies: node:crypto only.
import { createHash, timingSafeEqual } from "node:crypto";

/** The current certificate's pin plus up to three backups. */
export const MAX_PINS = 4;

export class PinError extends Error {}

/**
 * Parse `tls.pin_sha256`.
 * @param raw the config value (undefined or "" = no pin; anything but a string is an error).
 * @returns the lowercase hex digests.
 * @throws PinError on a non-string, an empty entry, a malformed digest or more than MAX_PINS pins.
 */
export function parsePins(raw: unknown): string[] {
  if (raw === undefined || raw === null) return [];
  if (typeof raw !== "string") throw new PinError("tls.pin_sha256 must be a string");
  if (!raw.trim()) return [];
  const parts = raw.split(",");
  if (parts.length > MAX_PINS) throw new PinError(`tls.pin_sha256 holds at most ${MAX_PINS} pins (comma-separated)`);
  return parts.map((p) => {
    const pin = p.trim().replace(/:/g, "").toLowerCase();
    if (!/^[0-9a-f]{64}$/.test(pin)) throw new PinError("tls.pin_sha256 must be a 32-byte SHA-256 hex digest, or several separated by commas");
    return pin;
  });
}

/** True when the SHA-256 of `der` (the leaf certificate) equals one of `pins`. SECURITY: constant time per pin. */
export function pinMatches(der: Buffer, pins: string[]): boolean {
  const got = createHash("sha256").update(der).digest();
  return pins.some((p) => timingSafeEqual(got, Buffer.from(p, "hex")));
}
