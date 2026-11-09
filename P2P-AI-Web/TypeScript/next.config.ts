// Security headers for every response (CWE-693, ASVS V14.4, STIG APSC-DV-002460).
// The Content-Security-Policy for HTML pages is NOT set here: src/proxy.ts gives each page request its own
// nonce policy (no 'unsafe-inline' for scripts). This file sets the shared headers for every response and a
// deny-all CSP for API routes and build assets, which are never meant to render as documents.
import type { NextConfig } from "next";
import { NON_PAGE_CSP } from "./src/lib/csp";

// Headers every response carries, pages included.
const common = [
  { key: "X-Content-Type-Options", value: "nosniff" }, // SECURITY: no MIME sniffing (CWE-430)
  { key: "X-Frame-Options", value: "DENY" }, // SECURITY: legacy clickjacking guard next to frame-ancestors (CWE-1021)
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=()" },
  { key: "Cross-Origin-Opener-Policy", value: "same-origin" },
  { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" }, // SECURITY: HTTPS only (NIST SC-8)
];

const nextConfig: NextConfig = {
  poweredByHeader: false,
  // The container image (Dockerfile) sets NEXT_OUTPUT_STANDALONE=1 to get a self-contained server
  // (.next/standalone) that runs with plain `node server.js`. SECURITY: the production image then
  // ships only the traced runtime files, with no dev dependencies, no package manager and no build
  // toolchain (CIS Docker 4.3, NIST CM-7). Local `next start` and the e2e tests keep the default output.
  output: process.env.NEXT_OUTPUT_STANDALONE === "1" ? "standalone" : undefined,
  async headers() {
    return [
      { source: "/:path*", headers: common },
      // SECURITY: deny-all CSP for non-page responses (defense in depth if one is ever opened as a document).
      { source: "/api/:path*", headers: [{ key: "Content-Security-Policy", value: NON_PAGE_CSP }] },
      { source: "/_next/static/:path*", headers: [{ key: "Content-Security-Policy", value: NON_PAGE_CSP }] },
    ];
  },
};

export default nextConfig;
