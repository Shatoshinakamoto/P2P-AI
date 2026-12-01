// File (copy of decentralized/protocol/src/, kept identical; the shared vectors test guards parity): src/protocol/advert.ts
// Purpose: the signed gateway advertisement (design section 3.3): build, sign, verify, and the directory's replace rule.
// Inputs: attacker-controlled JSON text from a directory or peer. Outputs: a validated Advert or an error code.
// Security controls: Ed25519 signature (CWE-345), id derived from key (CWE-290), seq + expiry against replay (CWE-294),
//   HTTPS-only endpoints without private targets (CWE-918), unknown fields rejected (CWE-20), size caps (CWE-400).
//   Optional `reach` (ADR-026, 2026-11-16): relay and rendezvous URLs pass the same endpoint rules; an endpoint may use
//   the relay name `<gateway_id>.reach.p2p-ai.invalid` only with relays listed and only for this advert's own id, so a
//   record cannot point nodes at another gateway's relay name (CWE-345, CWE-601).
//   Optional `client_access` (ADR-028 client side, 2026-11-17): the operator's signed statement that people may use this
//   gateway as a client, how to get a key and what happens to prompts. Exact keys, closed value sets, public https URLs
//   only (never a relay name, CWE-918), so a record cannot promise a door that is not there (CWE-451) or point a user
//   at an internal address. It is information for a person deciding whether to connect, never a credential.
//   Optional `offers` (ADR-037 P3c, 2026-12-01): `{ "sandbox": boolean }`, the operator's signed statement that this
//   gateway runs its own sandbox (a tools node beside or inside it), so a node with only models can still be used for
//   toolkits there. Exactly one key, a boolean (CWE-20). A hint for choosing a gateway (ADR-037 P4 auto-join), never a
//   right: work still goes through the attach handshake and the gateway's trust levels.
//   Optional `tls_pin_sha256` (ADR-037 P4, 2026-12-01): 64 lowercase hex, the SHA-256 of the DER leaf certificate the
//   gateway serves on its attach and API endpoints. A volunteer gateway with its own private CA has no certificate a
//   stranger's node can check against a public root; the pin sits inside the signed body, so a directory or a network
//   attacker cannot change it without breaking the signature (CWE-345), and a node that auto-joins checks the served
//   leaf against it (CWE-295). Exact format only (CWE-20).
import { canonicalize, parseStrict } from "./canonical.js";
import { GatewayKey, gatewayIdOf, verifySig, b64decode } from "./keys.js";
import { validateEndpoint } from "./endpoint.js";

export const MAX_LIFETIME_S = 86400;
export const MAX_SKEW_S = 120;
export const MAX_ADVERT_BYTES = 4096;
export const ENROLLMENT = ["closed", "approval", "open"] as const;
const SIG_PREFIX = "P2PAD-V1\n";

export interface Advert {
  v: 1;
  gateway_id: string;
  public_key: string; // base64, 32 bytes
  endpoints: { api: string; attach: string; probe: string };
  seq: number;
  issued_at: number; // unix seconds
  expires_at: number;
  // The identity a node pins when it attaches (the gateway's node-attach id and Ed25519 public key, hex). Separate from
  // gateway_id/public_key, which are the discovery signing identity.
  node_gateway_id: string;
  node_public_key: string;
  enrollment: (typeof ENROLLMENT)[number];
  offers_public: boolean;
  // Where member gateways join this gateway's federation hub (https URL) and the hub's command public key (64 hex);
  // "" for both when the gateway does not take public consumers.
  hub_url: string;
  hub_public_key: string;
  summary: { models: string[]; nodes: { private: number; trusted: number; public: number }; region: string };
  terms_url: string; // "" when none
  contact: string; // "" when none
  // ADR-026: how to reach a gateway that has no open port. Absent for a gateway reachable at its endpoints directly.
  // Parsers older than 2026-11-16 refuse a record that carries it, so gateways emit it only when configured.
  reach?: Reach;
  // ADR-028 client side: present only when the operator opts in to being listed for users. Parsers older than
  // 2026-11-17 refuse a record that carries it, so gateways emit it only when configured.
  client_access?: ClientAccess;
  // ADR-037 P3c: what the gateway offers beyond the fields above. Parsers older than 2026-12-01 refuse a record that
  // carries it, so gateways emit it only when they have something to offer.
  offers?: Offers;
  // ADR-037 P4: SHA-256 (64 lowercase hex) of the DER leaf certificate on the attach and API endpoints. Parsers older
  // than 2026-12-01 refuse a record that carries it, so gateways emit it only when configured.
  tls_pin_sha256?: string;
  sig?: string;
}

/** What the gateway offers (ADR-037 P3c): exactly OFFER_KEYS. */
export interface Offers {
  sandbox: boolean; // the gateway runs its own sandbox (GATEWAY_SANDBOX=local or its own tools node)
}
export const OFFER_KEYS = ["sandbox"] as const;

/** How a person gets access to this gateway as a client, and what it does with their prompts. */
export interface ClientAccess {
  mode: (typeof CLIENT_MODES)[number]; // "key": ask the operator for a key; "signup": open sign-up page
  api_url: string; // where clients send requests (public https)
  signup_url: string; // "" for mode key; the sign-up page for mode signup
  features: (typeof CLIENT_FEATURES)[number][]; // 1-3, no repeats
  terms_url: string; // "" when none
  logs_prompts: boolean; // the operator's statement: prompts are kept in logs
  retention_days: number; // how long logged prompts are kept, 0-3650 (0 when not logged)
}

export const CLIENT_MODES = ["key", "signup"] as const;
export const CLIENT_FEATURES = ["chat", "openai_api", "agent_runs"] as const;
export const MAX_RETENTION_DAYS = 3650;
const CLIENT_KEYS = ["mode", "api_url", "signup_url", "features", "terms_url", "logs_prompts", "retention_days"];

/** Relays (1 to 4) hold the gateway's outbound tunnel; rendezvous services (0 to 4) swap hole-punching candidates. */
export interface Reach { relays: string[]; rendezvous: string[] }

export const REACH_SUFFIX = ".reach.p2p-ai.invalid";
export const MAX_REACH_URLS = 4;

export type AdvertError =
  | "too_large" | "bad_json" | "bad_shape" | "bad_key" | "bad_id" | "bad_endpoint" | "bad_time" | "expired"
  | "bad_enrollment" | "bad_signature";

const TOP = ["v", "gateway_id", "public_key", "endpoints", "seq", "issued_at", "expires_at", "node_gateway_id", "node_public_key", "enrollment", "offers_public", "hub_url", "hub_public_key", "summary", "terms_url", "contact", "reach", "client_access", "offers", "tls_pin_sha256", "sig"];

function signedBytes(a: Advert): Buffer {
  const { sig: _s, ...body } = a;
  return Buffer.from(SIG_PREFIX + canonicalize(body));
}

/** Signs an advertisement body with the gateway key and returns the wire text. @throws Error on an invalid body. */
export function signAdvert(key: GatewayKey, body: Omit<Advert, "sig" | "gateway_id" | "public_key" | "v">, allowPrivate = false): string {
  const a: Advert = { v: 1, gateway_id: key.id, public_key: key.publicKey.toString("base64"), ...body };
  const r = checkShape(a, allowPrivate);
  if (r) throw new Error("invalid advert: " + r);
  a.sig = key.sign(signedBytes(a)).toString("base64");
  return canonicalize(a);
}

function isInt(x: unknown): x is number { return typeof x === "number" && Number.isSafeInteger(x) && x >= 0; }
function isStr(x: unknown, max: number): x is string { return typeof x === "string" && x.length <= max && !/[\u0000-\u001f\u007f]/.test(x); }

/** Checks the optional reach object: exactly the keys relays (1-4 URLs) and rendezvous (0-4 URLs), no duplicates. */
function checkReach(r: unknown, allowPrivate: boolean): boolean {
  if (!r || typeof r !== "object" || Array.isArray(r)) return false;
  const keys = Object.keys(r);
  if (keys.length !== 2 || !keys.includes("relays") || !keys.includes("rendezvous")) return false;
  const { relays, rendezvous } = r as Reach;
  const list = (x: unknown, min: number) => Array.isArray(x) && x.length >= min && x.length <= MAX_REACH_URLS &&
    new Set(x).size === x.length && x.every((u) => isStr(u, 256) && !isReachHost(u) && validateEndpoint(u, allowPrivate) !== null);
  return list(relays, 1) && list(rendezvous, 0);
}

/**
 * Checks the optional client_access object: exactly CLIENT_KEYS; mode in CLIENT_MODES; api_url a public https URL;
 * signup_url "" for key and a public https URL for signup; features 1-3 distinct values of CLIENT_FEATURES; terms_url
 * "" or a public https URL; logs_prompts a boolean; retention_days 0-3650 and 0 when prompts are not logged.
 * SECURITY: no relay names in any URL (a user's client has no relay dialer), no private targets (CWE-918).
 */
function checkClientAccess(c: unknown, allowPrivate: boolean): boolean {
  if (!c || typeof c !== "object" || Array.isArray(c)) return false;
  const keys = Object.keys(c);
  if (keys.length !== CLIENT_KEYS.length || !CLIENT_KEYS.every((k) => keys.includes(k))) return false;
  const x = c as ClientAccess;
  const url = (u: unknown) => isStr(u, 256) && u !== "" && !isReachHost(u) && validateEndpoint(u, allowPrivate) !== null;
  if (!(CLIENT_MODES as readonly string[]).includes(x.mode)) return false;
  if (!url(x.api_url)) return false;
  if (x.mode === "key" ? x.signup_url !== "" : !url(x.signup_url)) return false;
  const f = x.features;
  if (!Array.isArray(f) || f.length < 1 || f.length > CLIENT_FEATURES.length || new Set(f).size !== f.length ||
    !f.every((v) => (CLIENT_FEATURES as readonly string[]).includes(v))) return false;
  if (x.terms_url !== "" && !url(x.terms_url)) return false;
  if (typeof x.logs_prompts !== "boolean") return false;
  if (!isInt(x.retention_days) || x.retention_days > MAX_RETENTION_DAYS) return false;
  if (!x.logs_prompts && x.retention_days !== 0) return false;
  return true;
}

/**
 * Checks the optional offers object: exactly OFFER_KEYS, each a boolean. SECURITY: closed key set and types (CWE-20);
 * the value is a signed hint only and grants nothing.
 */
function checkOffers(o: unknown): boolean {
  if (!o || typeof o !== "object" || Array.isArray(o)) return false;
  const keys = Object.keys(o);
  if (keys.length !== OFFER_KEYS.length || !OFFER_KEYS.every((k) => keys.includes(k))) return false;
  return typeof (o as Offers).sandbox === "boolean";
}

/** True when the URL's host is a relay name (any id). */
function isReachHost(url: unknown): boolean {
  if (typeof url !== "string") return false;
  try { return new URL(url).hostname.toLowerCase().endsWith(REACH_SUFFIX); } catch { return false; }
}

/**
 * An endpoint is either a normal public HTTPS URL, or, when the advert lists relays, an https URL whose host is exactly
 * this gateway's relay name. SECURITY: a relay name for another id, or any relay name without relays, is refused.
 */
function endpointOK(url: unknown, allowPrivate: boolean, a: Advert): boolean {
  if (!isReachHost(url)) return validateEndpoint(url, allowPrivate) !== null;
  if (a.reach === undefined || typeof url !== "string" || url.length > 256) return false;
  let u: URL;
  try { u = new URL(url); } catch { return false; }
  return u.protocol === "https:" && !u.username && !u.password && !u.hash && u.hostname === a.gateway_id + REACH_SUFFIX;
}

function checkShape(a: Advert, allowPrivate: boolean): AdvertError | null {
  if (a.v !== 1) return "bad_shape";
  if (!a.endpoints || typeof a.endpoints !== "object" || !a.summary || typeof a.summary !== "object") return "bad_shape";
  if (a.reach !== undefined && !checkReach(a.reach, allowPrivate)) return "bad_shape";
  if (a.client_access !== undefined && !checkClientAccess(a.client_access, allowPrivate)) return "bad_shape";
  if (a.offers !== undefined && !checkOffers(a.offers)) return "bad_shape";
  // SECURITY: exactly 64 lowercase hex; the pin is only as good as its exact form (CWE-20, CWE-295).
  if (a.tls_pin_sha256 !== undefined && (typeof a.tls_pin_sha256 !== "string" || !/^[0-9a-f]{64}$/.test(a.tls_pin_sha256))) return "bad_shape";
  for (const k of ["api", "attach", "probe"] as const) if (!endpointOK(a.endpoints[k], allowPrivate, a)) return "bad_endpoint";
  if (Object.keys(a.endpoints).length !== 3) return "bad_shape";
  if (!isInt(a.seq) || !isInt(a.issued_at) || !isInt(a.expires_at)) return "bad_shape";
  if (a.expires_at <= a.issued_at || a.expires_at - a.issued_at > MAX_LIFETIME_S) return "bad_time";
  if (!(ENROLLMENT as readonly string[]).includes(a.enrollment)) return "bad_enrollment";
  if (typeof a.node_gateway_id !== "string" || !/^[A-Za-z0-9._-]{1,64}$/.test(a.node_gateway_id)) return "bad_shape";
  if (typeof a.node_public_key !== "string" || !/^[0-9a-f]{64}$/.test(a.node_public_key)) return "bad_shape";
  if (typeof a.offers_public !== "boolean") return "bad_shape";
  // hub fields: both empty or both set; a set URL passes the endpoint rules, a set key is 64 lowercase hex.
  if (!isStr(a.hub_url, 256) || typeof a.hub_public_key !== "string") return "bad_shape";
  if ((a.hub_url === "") !== (a.hub_public_key === "")) return "bad_shape";
  if (a.hub_url !== "" && (isReachHost(a.hub_url) || validateEndpoint(a.hub_url, allowPrivate) === null || !/^[0-9a-f]{64}$/.test(a.hub_public_key))) return "bad_shape";
  const s = a.summary;
  if (!Array.isArray(s.models) || s.models.length > 64 || !s.models.every((m) => isStr(m, 128))) return "bad_shape";
  if (!s.nodes || !isInt(s.nodes.private) || !isInt(s.nodes.trusted) || !isInt(s.nodes.public)) return "bad_shape";
  if (!isStr(s.region, 32)) return "bad_shape";
  if (!isStr(a.terms_url, 256) || (a.terms_url !== "" && (isReachHost(a.terms_url) || validateEndpoint(a.terms_url, allowPrivate) === null))) return "bad_shape";
  if (!isStr(a.contact, 128)) return "bad_shape";
  return null;
}

/**
 * Verifies advertisement text. Order is fixed and fails closed: size, JSON, shape, key, id, signature, then time.
 * @param now unix seconds (injected for tests). @param allowPrivate INSECURE — DEV ONLY (lab loopback endpoints).
 * @returns {ok:true, advert} or {ok:false, error}.
 * Security: the signature is checked before time so an attacker cannot probe for "expired" without a valid signature.
 */
export function verifyAdvert(text: string, now: number, allowPrivate = false): { ok: true; advert: Advert } | { ok: false; error: AdvertError } {
  if (Buffer.byteLength(text) > MAX_ADVERT_BYTES) return { ok: false, error: "too_large" };
  let raw: unknown;
  try { raw = parseStrict(text, MAX_ADVERT_BYTES); } catch { return { ok: false, error: "bad_json" }; }
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return { ok: false, error: "bad_shape" };
  if (Object.keys(raw).some((k) => !TOP.includes(k))) return { ok: false, error: "bad_shape" }; // unknown field: reject
  const a = raw as Advert;
  const shape = checkShape(a, allowPrivate);
  if (shape) return { ok: false, error: shape };
  const pk = b64decode(a.public_key, 32);
  if (!pk) return { ok: false, error: "bad_key" };
  if (a.gateway_id !== gatewayIdOf(pk)) return { ok: false, error: "bad_id" };
  const sig = typeof a.sig === "string" ? b64decode(a.sig, 64) : null;
  if (!sig || !verifySig(pk, signedBytes(a), sig)) return { ok: false, error: "bad_signature" };
  if (now + MAX_SKEW_S < a.issued_at) return { ok: false, error: "bad_time" };
  if (now >= a.expires_at) return { ok: false, error: "expired" };
  return { ok: true, advert: a };
}

/**
 * Directory replace rule: keep the record with the higher seq per gateway id; an equal or lower seq is refused
 * (replay of an old record, CWE-294). A new key under the same id is impossible because the id derives from the key.
 */
export function shouldReplace(existing: Advert | undefined, incoming: Advert): boolean {
  return !existing || incoming.seq > existing.seq;
}
