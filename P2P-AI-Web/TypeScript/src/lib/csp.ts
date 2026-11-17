// Content-Security-Policy builder shared by the request proxy (src/proxy.ts), next.config.ts and the tests.
//
// Purpose: one place that defines the browser policy for every response the web app sends.
//   * Pages (HTML) get a per-request nonce policy: only scripts and <style> blocks that carry this request's
//     nonce run, plus scripts those scripts load ('strict-dynamic'). No 'unsafe-inline' for scripts.
//   * Everything else (API JSON, static files) gets a "deny everything" policy, since no browser should ever
//     render those as documents.
// Inputs: the nonce (from the proxy) and whether the server runs in development mode.
// Trust boundary: the output is sent to browsers; nothing in it comes from the request.
// SECURITY: XSS mitigation in depth (CWE-79, CWE-693; OWASP ASVS V14.4.3 / V50 browser security;
// NIST SP 800-53 SI-10, SC-18 mobile code). The nonce is 128 bits from the Web Crypto CSPRNG (CWE-330).
// Dependencies: none (Web Crypto is built into Node and the Next.js proxy runtime).

/**
 * Creates a fresh CSP nonce.
 * @returns base64 text of 16 random bytes (128 bits), unique per request.
 * SECURITY: an attacker who injects markup must guess this value to run script, so it comes from the CSPRNG
 * (crypto.getRandomValues), never Math.random (CWE-338), and it is never reused across requests.
 */
export function makeNonce(): string {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  let bin = "";
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin);
}

/**
 * Builds the CSP for HTML pages.
 * @param nonce value from makeNonce(); must be base64 text (checked, so a bad caller cannot break the header).
 * @param dev true under `next dev`, which needs eval (React debug stacks) and a websocket for hot reload.
 * @returns the header value.
 * @throws Error when the nonce is not base64 (header injection guard, CWE-113).
 *
 * Directive notes:
 *   script-src  'nonce-…' 'strict-dynamic': Next.js stamps the nonce on its own bootstrap and chunk scripts.
 *               'strict-dynamic' lets those trusted scripts load further chunks; host allow-lists and
 *               'unsafe-inline' are then ignored by CSP3 browsers. 'self' stays as a CSP2 fallback only.
 *   style-src   nonce for <style> blocks. In development Next.js injects styles without the nonce, so dev keeps
 *               'unsafe-inline' for styles (never for scripts in production).
 *   style-src-attr 'none': no style="…" attributes at all. Progress bars and charts are SVG geometry attributes
 *               (components/ui.tsx Fill and Columns), so injected markup cannot restyle the page (CSS-based UI
 *               redress, attribute-selector exfiltration). Closes the accepted risk logged 2026-11-08.
 */
export function pageCsp(nonce: string, dev: boolean): string {
  // SECURITY: allow-list the nonce format so the value can never carry ';' or a newline into the header.
  if (!/^[A-Za-z0-9+/]{22}==$/.test(nonce)) throw new Error("invalid CSP nonce");
  return [
    "default-src 'self'",
    // SECURITY: no 'unsafe-inline' for scripts; injected <script> without the nonce is blocked (CWE-79).
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${dev ? " 'unsafe-eval'" : ""}`,
    `style-src 'self' ${dev ? "'unsafe-inline'" : `'nonce-${nonce}'`}`,
    // SECURITY: no inline style attributes (ASVS V14.4.3); React style props are not used in server-rendered markup.
    "style-src-attr 'none'",
    "img-src 'self' data: blob:",
    "font-src 'self' data:",
    // The browser only talks to this origin's /api routes; dev adds the hot-reload websocket.
    `connect-src 'self'${dev ? " ws: wss:" : ""}`,
    // SECURITY: clickjacking (CWE-1021), <base> hijack and form exfiltration are blocked.
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "object-src 'none'",
    "worker-src 'self' blob:",
    "manifest-src 'self'",
  ].join("; ");
}

/**
 * CSP for responses that are not pages (API JSON, static assets). Nothing may run or be framed.
 * SECURITY: if an API response is ever opened as a document (e.g. a reflected value in an error), the browser
 * refuses to run any script or load any resource from it (defense in depth for CWE-79).
 */
export const NON_PAGE_CSP = "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'";
