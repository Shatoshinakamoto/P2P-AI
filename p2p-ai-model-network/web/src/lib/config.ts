// Central, validated runtime configuration (12-factor: everything comes from env).
// SECURITY: secrets are never given insecure production defaults (ASVS V2/V14, NIST CM-6).

export const isProd = process.env.NODE_ENV === "production";

const num = (v: string | undefined, d: number) => {
  const n = Number(v);
  return Number.isFinite(n) && n > 0 ? n : d;
};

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
  simulatePeers: (process.env.SIMULATED_PEERS ?? "true") !== "false",
};
