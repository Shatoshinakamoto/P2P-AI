import { defineConfig } from "@playwright/test";
import { tmpdir } from "node:os";
import { join } from "node:path";

const PORT = 3111;
const db = join(tmpdir(), `p2p-e2e-${process.pid}.sqlite`);

// Runs against the production build (`npm run build` first) with an isolated throwaway database.
export default defineConfig({
  testDir: "./tests/e2e",
  timeout: 60_000,
  workers: 1,
  reporter: [["list"]],
  use: { baseURL: `http://127.0.0.1:${PORT}`, trace: "retain-on-failure" },
  webServer: {
    command: `npx next start -p ${PORT} -H 127.0.0.1`,
    url: `http://127.0.0.1:${PORT}/api/health`,
    timeout: 60_000,
    reuseExistingServer: false,
    env: {
      DB_PATH: db, ADMIN_EMAIL: "admin@e2e.test", ADMIN_PASSWORD: "e2e-admin-password-123", ALLOW_REGISTRATION: "true",
      COOKIE_SECURE: "false", ENGINE_MODE: "simulated", SIM_SPEED: "50", NODE_NO_WARNINGS: "1",
    },
  },
  projects: [{ name: "chromium", use: { browserName: "chromium" } }],
});
