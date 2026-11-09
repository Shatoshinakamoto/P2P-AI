// Next.js request proxy (Next 16's renamed "middleware"): gives every HTML page request a fresh CSP nonce.
//
// Flow: browser -> proxy (this file) -> page render. The proxy creates a nonce, puts the nonce policy on the
// *request* headers (Next.js reads it there and stamps the nonce on its own <script>/<style> tags while
// rendering) and on the *response* (the browser enforces it). Pages are rendered per request (see
// src/app/layout.tsx, which calls connection()), because a static page built ahead of time cannot carry a
// per-request nonce.
// Trust boundary: runs on untrusted requests, but reads nothing from them except the path the matcher uses.
// SECURITY: replaces the old static policy that needed script-src 'unsafe-inline' (CWE-79, CWE-693;
// ASVS V14.4.3; NIST SP 800-53 SI-10). See docs/features/content-security-policy.md.
// Dependencies: next/server only.
import { NextResponse, type NextRequest } from "next/server";
import { makeNonce, pageCsp } from "@/lib/csp";

/**
 * Adds the per-request nonce CSP to a page request and its response.
 * @param request the incoming page request (never an API route or static file; see `config.matcher`).
 * @returns a pass-through response carrying the Content-Security-Policy header.
 */
export function proxy(request: NextRequest) {
  const nonce = makeNonce();
  const csp = pageCsp(nonce, process.env.NODE_ENV === "development");
  const headers = new Headers(request.headers);
  // SECURITY: overwrite (never append to) any client-sent copies, so a request cannot choose its own nonce
  // or policy for the render (header spoofing, CWE-807).
  headers.set("x-nonce", nonce);
  headers.set("Content-Security-Policy", csp);
  const res = NextResponse.next({ request: { headers } });
  res.headers.set("Content-Security-Policy", csp);
  return res;
}

export const config = {
  matcher: [
    {
      // Pages only: API routes, build assets and public files with an extension get the static deny-all
      // policy from next.config.ts instead.
      source: "/((?!api/|_next/static|_next/image|favicon.ico|.*\\.[A-Za-z0-9]+$).*)",
      // Router prefetches fetch RSC payloads, not HTML documents, so they need no nonce (Next.js guidance).
      missing: [
        { type: "header", key: "next-router-prefetch" },
        { type: "header", key: "purpose", value: "prefetch" },
      ],
    },
  ],
};
