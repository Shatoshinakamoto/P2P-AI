// Central, validated runtime configuration (12-factor: everything comes from env).
// SECURITY: secrets are never given insecure production defaults (ASVS V2/V14, NIST CM-6).

export const isProd = process.env.NODE_ENV === "production";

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

export const config = {
  dbPath: process.env.DB_PATH || "./data/p2p.sqlite",
  ollamaUrl: (process.env.OLLAMA_URL || "").replace(/\/+$/, ""),
  // "auto" uses Ollama when reachable, "simulated" never calls it, "ollama" requires it.
  engineMode: (process.env.ENGINE_MODE || "auto") as "auto" | "simulated" | "ollama",
  simSpeed: num(process.env.SIM_SPEED, 1), // >1 makes the simulated pipeline faster (tests)
  // SECURITY: no built-in admin credentials in any mode. The bootstrap admin is created only when both are set
  // explicitly and no admin exists yet (see seed.ts); remove them from the environment afterwards (CWE-798).
  adminEmail: (process.env.ADMIN_EMAIL || "").trim().toLowerCase(),
  adminPassword: process.env.ADMIN_PASSWORD || "",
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
  gatewayAdminKey: process.env.GATEWAY_ADMIN_KEY || "",
  gatewayRoutingMode: process.env.GATEWAY_ROUTING_MODE || "", // "", "climb" or "tiered" (sent as X-P2P-Mode)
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
  simulatePeers: (process.env.SIMULATED_PEERS ?? "true") !== "false",
  // Public contact for compute suppliers (enrollment tokens, questions), shown on /support. https: or mailto: only.
  supportContact: contactLink(process.env.SUPPORT_CONTACT),
};
