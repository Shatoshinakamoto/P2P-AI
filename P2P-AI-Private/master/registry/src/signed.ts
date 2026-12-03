// File: master/registry/src/signed.ts
// Purpose: the master's signed lists (ADR-032, P2P-AI docs/features/master-gateway-design.md): the online key that signs
//   GET /v1/stuns and GET /v1/gateways, the root-signed certificate of that online key, and the verifier that apps use
//   (the desktop's Rust verifier in phase 5 must match these bytes; the test vectors in tests/ pin them).
// Inputs / trust boundaries: key files from the operator (secret, 0600, NIST SP 800-57); a list document read by an
//   app from the network (untrusted until verifyMasterList says yes).
// Security controls:
//   - Two-level keys (NIST SP 800-57 §5.3): the ROOT key stays offline and signs only a short-lived certificate of the
//     ONLINE key (at most 120 days, rotated every 90). Apps pin the root public key (decision M7), so losing the online
//     key never needs an app update (CWE-321, CWE-798: no key in code).
//   - Every signature is Ed25519 over canonical JSON with a domain prefix, so a signature of one kind can never be
//     replayed as another (CWE-345, CWE-347).
//   - Lists expire (one hour): a stale or replayed list stops working (CWE-294). The verifier fails closed on any
//     malformed field (CWE-20, CWE-636).
// Dependencies: node:crypto and node:fs (built-ins) and the public protocol's canonical JSON and key helpers
//   (decentralized/protocol, pinned commit in master/SOURCE.md) so every language signs identical bytes.

import { readFileSync, statSync } from "node:fs";
import { canonicalize, parseStrict, GatewayKey, verifySig, b64decode } from "../../protocol/src/index.js";

/** Domain prefixes: the signed bytes are PREFIX + canonical JSON. */
export const CERT_PREFIX = "P2PMASTER-CERT-V1\n";
export const LIST_PREFIX = "P2PMASTER-LIST-V1\n";
/** Longest life of an online key certificate (days) and of a list (seconds). */
export const MAX_CERT_DAYS = 120;
export const LIST_LIFETIME_S = 3600;
/** The list kinds the master signs. SECURITY: allow-list; a verifier asks for one kind and refuses the others. */
export type ListKind = "stuns_list" | "gateways_list";

export interface OnlineCert { v: 1; kind: "online_key_cert"; online_public_key: string; not_before: number; not_after: number }
export interface MasterList<T> { list: { v: 1; kind: ListKind; issued_at: number; expires_at: number; items: T[] }; sig: string; cert: OnlineCert; cert_sig: string }

/**
 * Reads a 64-hex Ed25519 seed from an owner-only file.
 * @param path file path; @param what name for the error message (never the content).
 * @throws Error when the file is missing, readable by group or others, or not exactly 64 hex characters.
 * SECURITY: refuses a group/world-readable key (CWE-732, NIST SC-12); the seed is never logged (CWE-532).
 */
export function readSeedFile(path: string, what: string): Buffer {
  const st = statSync(path);
  if (process.platform !== "win32" && (st.mode & 0o077) !== 0) throw new Error(`${what} must not be readable by group or others (chmod 600)`);
  const hex = readFileSync(path, "utf8").trim();
  if (!/^[0-9a-f]{64}$/.test(hex)) throw new Error(`${what} must hold 64 lowercase hex characters`);
  return Buffer.from(hex, "hex");
}

/**
 * Signs a certificate for an online key. Run on the offline machine that holds the root key (keytool.ts cert).
 * @param root the root key; @param onlinePublicKey 32 bytes; @param notBefore unix seconds; @param days 1..MAX_CERT_DAYS.
 * @returns the certificate and its root signature (base64).
 */
export function signOnlineCert(root: GatewayKey, onlinePublicKey: Buffer, notBefore: number, days: number): { cert: OnlineCert; cert_sig: string } {
  if (onlinePublicKey.length !== 32 || !Number.isInteger(days) || days < 1 || days > MAX_CERT_DAYS) throw new Error("bad certificate request");
  const cert: OnlineCert = { v: 1, kind: "online_key_cert", online_public_key: onlinePublicKey.toString("base64"), not_before: notBefore, not_after: notBefore + days * 86400 };
  return { cert, cert_sig: root.sign(Buffer.from(CERT_PREFIX + canonicalize(cert))).toString("base64") };
}

/** The online signer of the running registry: its key plus the certificate the root gave it. */
export class ListSigner {
  /**
   * @param key the online key; @param cert its certificate and root signature (from REGISTRY_ONLINE_CERT_FILE).
   * @throws Error when the certificate is not for this key. SECURITY: a mismatched pair fails at start (CWE-636).
   */
  constructor(private key: GatewayKey, private certDoc: { cert: OnlineCert; cert_sig: string }) {
    if (certDoc?.cert?.online_public_key !== key.publicKey.toString("base64")) throw new Error("the online certificate is not for the online key");
  }
  /** @returns the certificate's end (unix seconds), so the server can warn before it runs out. */
  get notAfter(): number { return this.certDoc.cert.not_after; }
  /**
   * Signs a list. @param kind list kind; @param items list entries (canonical-JSON values); @param now unix seconds.
   * @returns the full document to serve.
   */
  sign<T>(kind: ListKind, items: T[], now: number): MasterList<T> {
    const list = { v: 1 as const, kind, issued_at: now, expires_at: now + LIST_LIFETIME_S, items };
    return { list, sig: this.key.sign(Buffer.from(LIST_PREFIX + canonicalize(list))).toString("base64"), ...this.certDoc };
  }
}

export type VerifyError = "malformed" | "bad_cert" | "cert_expired" | "bad_sig" | "list_expired" | "wrong_kind";

/**
 * Verifies a list document the way an app must: root-signed certificate in its window, list signed by that online
 * key, the asked-for kind, not expired.
 * @param text the response body (untrusted); @param rootKeys pinned root public keys (32 bytes each; two during a root
 *   rotation); @param kind the expected list kind; @param now unix seconds.
 * @returns the items, or the reason it was refused. SECURITY: strict parse (no duplicate keys, CWE-694), fail closed.
 */
export function verifyMasterList(text: string, rootKeys: Buffer[], kind: ListKind, now: number): { ok: true; items: unknown[]; expires_at: number } | { ok: false; error: VerifyError } {
  let d: any;
  try { d = parseStrict(text, 1 << 20); } catch { return { ok: false, error: "malformed" }; }
  const c = d?.cert, l = d?.list;
  if (!c || !l || typeof d.sig !== "string" || typeof d.cert_sig !== "string" || c.v !== 1 || c.kind !== "online_key_cert"
    || !Number.isSafeInteger(c.not_before) || !Number.isSafeInteger(c.not_after) || l.v !== 1 || !Array.isArray(l.items)
    || !Number.isSafeInteger(l.issued_at) || !Number.isSafeInteger(l.expires_at)) return { ok: false, error: "malformed" };
  const online = b64decode(c.online_public_key, 32), certSig = b64decode(d.cert_sig, 64), sig = b64decode(d.sig, 64);
  if (!online || !certSig || !sig) return { ok: false, error: "malformed" };
  const certBytes = Buffer.from(CERT_PREFIX + canonicalize({ v: c.v, kind: c.kind, online_public_key: c.online_public_key, not_before: c.not_before, not_after: c.not_after }));
  if (!rootKeys.some((k) => verifySig(k, certBytes, certSig))) return { ok: false, error: "bad_cert" };
  if (now < c.not_before || now >= c.not_after || c.not_after - c.not_before > MAX_CERT_DAYS * 86400) return { ok: false, error: "cert_expired" };
  if (!verifySig(online, Buffer.from(LIST_PREFIX + canonicalize(l)), sig)) return { ok: false, error: "bad_sig" };
  if (l.kind !== kind) return { ok: false, error: "wrong_kind" };
  // SECURITY: a list from the future or past its end is refused; at most one lifetime long (CWE-294).
  if (now >= l.expires_at || l.issued_at > now + 300 || l.expires_at - l.issued_at > LIST_LIFETIME_S) return { ok: false, error: "list_expired" };
  return { ok: true, items: l.items, expires_at: l.expires_at };
}
