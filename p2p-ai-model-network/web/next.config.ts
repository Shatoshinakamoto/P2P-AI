// Security headers for every response (CWE-693, ASVS V14.4, STIG APSC-DV-002460).
// SECURITY-WARNING: script-src needs 'unsafe-inline' because Next.js injects inline bootstrap scripts;
// TODO(security): switch to per-request nonces via proxy.ts once the app needs third-party content.
import type { NextConfig } from "next";

const dev = process.env.NODE_ENV !== "production";
const csp = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline'${dev ? " 'unsafe-eval'" : ""}`,
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self' data:",
  `connect-src 'self'${dev ? " ws: wss:" : ""}`,
  "frame-ancestors 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "object-src 'none'",
].join("; ");

const nextConfig: NextConfig = {
  poweredByHeader: false,
  // The container image (Dockerfile) sets NEXT_OUTPUT_STANDALONE=1 to get a self-contained server
  // (.next/standalone) that runs with plain `node server.js`. SECURITY: the production image then
  // ships only the traced runtime files, with no dev dependencies, no package manager and no build
  // toolchain (CIS Docker 4.3, NIST CM-7). Local `next start` and the e2e tests keep the default output.
  output: process.env.NEXT_OUTPUT_STANDALONE === "1" ? "standalone" : undefined,
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "Content-Security-Policy", value: csp },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=()" },
          { key: "Cross-Origin-Opener-Policy", value: "same-origin" },
          { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" },
        ],
      },
    ];
  },
};

export default nextConfig;
