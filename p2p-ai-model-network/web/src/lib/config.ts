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
  adminEmail: (process.env.ADMIN_EMAIL || (isProd ? "" : "admin@p2p.local")).toLowerCase(),
  adminPassword: process.env.ADMIN_PASSWORD || (isProd ? "" : "admin-change-me-now"),
  registrationOpen: (process.env.ALLOW_REGISTRATION ?? "true") !== "false",
  trustProxy: process.env.TRUST_PROXY === "true",
  secureCookies: process.env.COOKIE_SECURE ? process.env.COOKIE_SECURE === "true" : isProd,
  sessionTtlSec: num(process.env.SESSION_TTL_SEC, 60 * 60 * 24 * 7),
  maxBodyBytes: num(process.env.MAX_BODY_BYTES, 1_000_000),
  simulatePeers: (process.env.SIMULATED_PEERS ?? "true") !== "false",
};
