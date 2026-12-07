// Central, validated runtime configuration (12-factor: everything comes from env).
// SECURITY: secrets are never given insecure production defaults (ASVS V2/V14, NIST CM-6).

import { readFileSync, statSync } from "node:fs";
import { sampleRatio } from "./tracecontext";

export const isProd = process.env.NODE_ENV === "production";

/** Largest secret file read (a key or password is far shorter; a wrong path to a log must not fill memory). */
const MAX_SECRET_FILE = 4096;

/**
 * Reads a secret from `<NAME>_FILE` (a Docker/Compose secret file, preferred) or `<NAME>`.
 * @param name environment variable name, for example GATEWAY_ADMIN_KEY
 * @param env the environment to read (process.env; a parameter for tests)
 * @returns the value with one trailing newline removed, or "" when neither is set
 * @throws Error when both are set, or the file is not a readable regular file of at most 4096 bytes
 * Security: secrets come from files, not the environment, where `docker inspect` and child processes see them
 * (CWE-526, NIST SC-28); setting both is refused rather than silently preferring one; error messages name the
 * variable, never the value or the file's content (CWE-532).
 */
export function secretFromEnv(name: string, env: Record<string, string | undefined> = process.env): string {
  const file = (env[`${name}_FILE`] || "").trim();
  const inline = env[name] || "";
  if (!file) return inline;
  if (inline) throw new Error(`set only one of ${name} and ${name}_FILE`);
  let text: string;
  try {
    // SECURITY: turbopackIgnore keeps the build tracer from copying the source tree for this operator path
    // (same reason as secretbox.ts).
    const st = statSync(/*turbopackIgnore: true*/ file);
    if (!st.isFile() || st.size > MAX_SECRET_FILE) throw new Error("bad file");
    text = readFileSync(/*turbopackIgnore: true*/ file, "utf8");
  } catch {
    throw new Error(`${name}_FILE must name a readable file of at most ${MAX_SECRET_FILE} bytes`);
  }
  return text.replace(/\r?\n$/, "");
}

const num = (v: string | undefined, d: number) => {
  const n = Number(v);
  return Number.isFinite(n) && n > 0 ? n : d;
};

/**
 * Validate the operator's public contact link for the support page (SUPPORT_CONTACT).
 * @param v raw environment value
 * @returns the normalized URL when it is `https:` or `mailto:` and at most 300 characters, otherwise "" (no link shown).
 * Security: only these two schemes reach an href, so a value such as `javascript:` can never become a script URL
 * (CWE-79, ASVS V5.1.4 / V5.3.5).
 */
export function contactLink(v: string | undefined): string {
  const raw = (v ?? "").trim();
  if (!raw || raw.length > 300) return "";
  try {
    const u = new URL(raw);
    return u.protocol === "https:" || u.protocol === "mailto:" ? u.href : "";
  } catch {
    return "";
  }
}

/**
 * Validate the relying party for the web app's own passkeys (WEB_WEBAUTHN_ORIGIN, webauthn.ts / passkeys.ts).
 * @param v raw environment value: the exact origin users open, for example `https://ai.example.org`
 * @returns `{origin, rpId}` (rpId = the host name without port), or null when unset (passkeys are then not offered)
 * @throws Error when set but not an https origin (http only for localhost) without path, query or user info
 * Security: the RP ID and origin are fixed by the operator, never taken from the request's Host header, so a forged
 * Host cannot change what a passkey is bound to (CWE-346, WebAuthn §7.1 step 9). Plain http is refused off loopback
 * because browsers only allow WebAuthn in a secure context (CWE-319).
 */
export function webauthnRelyingParty(v: string | undefined): { origin: string; rpId: string } | null {
  const raw = (v ?? "").trim();
  if (!raw) return null;
  let u: URL;
  try { u = new URL(raw); } catch { throw new Error("WEB_WEBAUTHN_ORIGIN must be an origin such as https://ai.example.org"); }
  // Browsers refuse IP addresses as an RP ID, so the only plain-http exception is the name "localhost".
  const loopback = u.hostname === "localhost";
  const okScheme = u.protocol === "https:" || (u.protocol === "http:" && loopback);
  if (!okScheme || u.username || u.password || u.search || u.hash || (u.pathname !== "/" && u.pathname !== "") || raw.replace(/\/$/, "") !== u.origin) {
    throw new Error("WEB_WEBAUTHN_ORIGIN must be an https origin without path, query or user info (http only for localhost)");
  }
  // SECURITY: an IP address is not a valid RP ID (WebAuthn §5.1.4.1); refuse it here rather than at the first ceremony.
  if (/^[\d.]+$/.test(u.hostname) || u.hostname.startsWith("[")) throw new Error("WEB_WEBAUTHN_ORIGIN must use a host name, not an IP address");
  return { origin: u.origin, rpId: u.hostname };
}

export const config = {
  dbPath: process.env.DB_PATH || "./data/p2p.sqlite",
  ollamaUrl: (process.env.OLLAMA_URL || "").replace(/\/+$/, ""),
  // "auto" uses Ollama when reachable, "simulated" never calls it, "ollama" requires it.
  engineMode: (process.env.ENGINE_MODE || "auto") as "auto" | "simulated" | "ollama",
  simSpeed: num(process.env.SIM_SPEED, 1), // >1 makes the simulated pipeline faster (tests)
  // SECURITY: no built-in admin credentials in any mode. The bootstrap admin is created only when both are set
  // explicitly and no admin exists yet (see seed.ts); remove them from the environment afterwards (CWE-798).
  adminEmail: (process.env.ADMIN_EMAIL || "").trim().toLowerCase(),
  // SECURITY: the bootstrap password may come from a secret file (ADMIN_PASSWORD_FILE; all-in-one setup).
  adminPassword: secretFromEnv("ADMIN_PASSWORD"),
  // SECURITY: registration is closed unless explicitly enabled (deny by default, ASVS V4.1).
  registrationOpen: process.env.ALLOW_REGISTRATION === "true",
  // Self-registrations allowed per client address and minute. SECURITY: bounded 1-1000 so a typo cannot switch the
  // throttle off (CWE-307, CWE-770); the default 10 suits the public internet. Raise it only behind a shared
  // address (campus NAT) or for automated tests.
  registerPerMin: Math.min(1000, Math.max(1, Math.floor(num(process.env.REGISTER_PER_MIN, 10)))),
  trustProxy: process.env.TRUST_PROXY === "true",
  secureCookies: process.env.COOKIE_SECURE ? process.env.COOKIE_SECURE === "true" : isProd,
  sessionTtlSec: num(process.env.SESSION_TTL_SEC, 60 * 60 * 24 * 7),
  maxBodyBytes: num(process.env.MAX_BODY_BYTES, 1_000_000),
  // Gateway mode: chat/models/admin views are served by a real P2P-AI gateway (P2P-AI-Gateways/*).
  // SECURITY: keys come only from env; the admin key is used server-side for read-only status/usage and never sent to browsers.
  gatewayUrl: (process.env.GATEWAY_URL || "").replace(/\/+$/, ""),
  gatewayKey: process.env.GATEWAY_API_KEY || "",
  // SECURITY: the gateway admin key may come from a secret file (GATEWAY_ADMIN_KEY_FILE; all-in-one setup).
  gatewayAdminKey: secretFromEnv("GATEWAY_ADMIN_KEY"),
  // A gateway key of role "key_issuer" (Go gateway): may only create user keys and delete the ones it created.
  // SECURITY: when set, per-user keys are issued and revoked with it instead of the admin key, so GATEWAY_ADMIN_KEY
  // can be left out of the web server entirely (least privilege, NIST AC-6). GATEWAY_KEY_ISSUER_KEY_FILE works too.
  gatewayKeyIssuerKey: secretFromEnv("GATEWAY_KEY_ISSUER_KEY"),
  gatewayRoutingMode: process.env.GATEWAY_ROUTING_MODE || "", // "", "climb" or "tiered" (sent as X-P2P-Mode)
  // Request tracing (tracecontext.ts): the share of completions sent to the gateway marked "sampled" in their
  // traceparent, 0..1 (default 1). Used only by a gateway with GATEWAY_TRACING_TRUST_PARENT=true.
  tracingSample: sampleRatio(process.env.WEB_TRACING_SAMPLE),
  // Per-user gateway keys (gateway-credentials.ts): "auto" (default: on when GATEWAY_ADMIN_KEY and WEB_DATA_KEY
  // are set), "true" (required, fail closed) or "false" (shared GATEWAY_API_KEY). Unknown values mean "true".
  // SECURITY: a typo must not silently weaken isolation, so anything unrecognised is treated as required.
  gatewayPerUserKeys: ((v) => (v === "auto" || v === "false" ? v : "true"))((process.env.GATEWAY_PER_USER_KEYS || "auto").trim().toLowerCase()) as "auto" | "true" | "false",
  // MFA (mfa.ts). MFA_REQUIRE_ADMIN=true: admin-only APIs refuse an admin who has not turned MFA on.
  // SECURITY: recommended in production (NIST SP 800-53 IA-2(1) for privileged accounts). Off by default so the
  // bootstrap admin can sign in and enroll first.
  mfaRequireAdmin: process.env.MFA_REQUIRE_ADMIN === "true",
  // TOTP HMAC: SHA1 (default; what authenticator apps support everywhere) or SHA256. See totp.ts.
  mfaAlgorithm: (process.env.MFA_TOTP_ALGORITHM?.toUpperCase() === "SHA256" ? "SHA256" : "SHA1") as "SHA1" | "SHA256",
  // Passkeys as a second factor (passkeys.ts): the exact origin users open, e.g. https://ai.example.org. Unset = the
  // web app offers authenticator codes only. SECURITY: phishing-resistant second factor (NIST SP 800-63B AAL2/AAL3).
  webauthn: webauthnRelyingParty(process.env.WEB_WEBAUTHN_ORIGIN),
  simulatePeers: (process.env.SIMULATED_PEERS ?? "true") !== "false",
  // Public contact for compute suppliers (enrollment tokens, questions), shown on /support. https: or mailto: only.
  supportContact: contactLink(process.env.SUPPORT_CONTACT),
};
