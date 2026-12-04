// File: decentralized/web/vite.config.ts
// Purpose: build and test settings of the web app. The build output (dist/) is static files served by the main gateway
//   (DGW_WEB_DIR) from the same origin, so the app needs no CORS and the CSP can say connect-src 'self'.
// Security: no source maps in the production build (CWE-200), no inline scripts (the CSP forbids them), dev server not exposed.
import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  build: { sourcemap: false, target: "es2022" },
  server: { host: "127.0.0.1", proxy: { "/v1": "http://127.0.0.1:8080", "/health": "http://127.0.0.1:8080" } },
  test: { environment: "jsdom", include: ["tests/**/*.test.{ts,tsx}"] },
});
