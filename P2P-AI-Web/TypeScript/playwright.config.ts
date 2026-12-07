import { defineConfig } from "@playwright/test";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { randomBytes } from "node:crypto";

const PORT = 3111;
const db = join(tmpdir(), `p2p-e2e-${process.pid}.sqlite`);
// Live mode (E2E_GATEWAY_URL set by the live runner; scripts/e2e-tiers.ps1 was removed in ADR-031): the app runs in gateway mode against a real
// gateway + nodes + Ollama, and only tests/live runs. Otherwise the simulated-engine suite runs.
const live = !!process.env.E2E_GATEWAY_URL;
// Compose mode (E2E_COMPOSE_WEB_URL set by `scripts/p2p.py docker-p2p --browser`, docs/commands/p2p-docker-smoke.md): the
// app already runs in the root docker-compose.yml stack behind the ingress, so no web server is started here and only
// tests/compose runs. SECURITY: the URL comes from the runner's environment and must be a loopback http URL (the
// ingress publishes on 127.0.0.1 only); anything else stops the run before a browser opens (CWE-918).
const composeUrl = process.env.E2E_COMPOSE_WEB_URL ?? "";
if (composeUrl && !/^http:\/\/127\.0\.0\.1:\d{1,5}$/.test(composeUrl)) throw new Error("E2E_COMPOSE_WEB_URL must be http://127.0.0.1:<port>");
const compose = !!composeUrl;

// Runs against the production build (`npm run build` first) with an isolated throwaway database.
export default defineConfig({
  testDir: compose ? "./tests/compose" : live ? "./tests/live" : "./tests/e2e",
  timeout: compose || live ? 240_000 : 60_000,
  workers: 1,
  reporter: [["list"]],
  // PW_CHROMIUM_PATH (optional): a Chromium binary to use instead of the one this @playwright/test version would
  // download, for machines that ship their own (a cloud test container). Read from the runner's environment only;
  // never set by the app. SECURITY: it names a local binary the operator chose; no download, no TLS change.
  use: { baseURL: compose ? composeUrl : `http://127.0.0.1:${PORT}`, trace: "retain-on-failure",
    ...(process.env.PW_CHROMIUM_PATH ? { launchOptions: { executablePath: process.env.PW_CHROMIUM_PATH } } : {}) },
  webServer: compose ? undefined : {
    command: `npx next start -p ${PORT} -H 127.0.0.1`,
    url: `http://127.0.0.1:${PORT}/api/health`,
    timeout: 60_000,
    reuseExistingServer: false,
    env: {
      DB_PATH: db, ADMIN_EMAIL: "admin@e2e.test", ADMIN_PASSWORD: "e2e-admin-password-123", ALLOW_REGISTRATION: "true", REGISTER_PER_MIN: "200", // the suite registers more than 10 users a minute
      COOKIE_SECURE: "false", ENGINE_MODE: "simulated", SIM_SPEED: "50", NODE_NO_WARNINGS: "1",
      // Throwaway data key for this test run only (MFA seeds); random each run, never a real secret.
      WEB_DATA_KEY: randomBytes(32).toString("base64"),
      // Passkeys (passkeys.spec.ts): the relying party is http://localhost:<port> (browsers refuse an IP as RP ID, and
      // allow plain http only for localhost). Test-only origin; production uses the public https origin.
      WEB_WEBAUTHN_ORIGIN: `http://localhost:${PORT}`,
      ...(live ? {
        GATEWAY_URL: process.env.E2E_GATEWAY_URL!, GATEWAY_API_KEY: process.env.E2E_GATEWAY_API_KEY ?? "",
        GATEWAY_ADMIN_KEY: process.env.E2E_GATEWAY_ADMIN_KEY ?? "", GATEWAY_ROUTING_MODE: process.env.E2E_ROUTING_MODE ?? "",
      } : {}),
    },
  },
  projects: [{ name: "chromium", use: { browserName: "chromium" } }],
});
