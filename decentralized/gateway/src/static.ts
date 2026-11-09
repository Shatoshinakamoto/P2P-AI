// File: decentralized/gateway/src/static.ts
// Purpose: serves the built web app (decentralized/web/dist) from the same origin as the API (DGW_WEB_DIR). The files are
//   read into memory ONCE at start-up, so a request never touches the file system and path tricks have nothing to reach.
// Inputs: the web build folder (operator-controlled), GET/HEAD requests. Outputs: the files with security headers.
// Security controls:
//   - strict Content-Security-Policy: scripts, styles and connections from this origin only, no framing, no base tag,
//     forms only to this origin (OWASP ASVS V14.4, CWE-79, CWE-1021);
//   - X-Content-Type-Options nosniff, Referrer-Policy no-referrer, Permissions-Policy denying camera/mic/geolocation (CWE-693);
//   - content types from an allow-list by extension; anything else is not served (CWE-434);
//   - size caps at load time (CWE-400); reserved API prefixes are never answered here, so the SPA fallback cannot mask them.
// Dependencies: node:fs, node:path.
import { readdirSync, readFileSync, statSync } from "node:fs";
import type http from "node:http";
import path from "node:path";

const TYPES: Record<string, string> = { ".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
  ".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon", ".webmanifest": "application/manifest+json", ".json": "application/json", ".txt": "text/plain; charset=utf-8", ".woff2": "font/woff2" };
export const CSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'";
const RESERVED = ["/v1/", "/api/", "/health", "/metrics", "/admin"];
const MAX_FILE = 5 * 1024 * 1024, MAX_TOTAL = 20 * 1024 * 1024;

export class WebApp {
  private files = new Map<string, { body: Buffer; type: string }>();
  constructor(dir: string) {
    let total = 0;
    const walk = (d: string, rel: string) => {
      for (const name of readdirSync(d)) {
        const full = path.join(d, name); const st = statSync(full); const r = rel + "/" + name;
        if (st.isDirectory()) { walk(full, r); continue; }
        const type = TYPES[path.extname(name).toLowerCase()];
        if (!st.isFile() || !type || name.endsWith(".map")) continue; // unknown types and source maps are not served
        if (st.size > MAX_FILE || (total += st.size) > MAX_TOTAL) throw new Error("web app folder is too large");
        this.files.set(r, { body: readFileSync(full), type });
      }
    };
    walk(dir, "");
    if (!this.files.has("/index.html")) throw new Error("DGW_WEB_DIR must contain index.html (run npm run build in decentralized/web)");
  }
  /** True for paths this module answers (everything that is not an API or base-gateway prefix). */
  owns(p: string): boolean { return !RESERVED.some((r) => (r.endsWith("/") ? p.startsWith(r) : p === r || p.startsWith(r + "/"))); }
  serve(req: http.IncomingMessage, res: http.ServerResponse, pathname: string): void {
    let key = pathname === "/" ? "/index.html" : pathname;
    let f = this.files.get(key);
    // SPA fallback: a path without a file extension is a client-side route; a missing asset stays 404.
    if (!f && !path.extname(pathname)) { key = "/index.html"; f = this.files.get(key); }
    if (!f) { res.writeHead(404, { "Content-Type": "text/plain; charset=utf-8", "X-Content-Type-Options": "nosniff" }); res.end("not found"); return; }
    res.writeHead(200, { "Content-Type": f.type, "Content-Length": f.body.length, "Content-Security-Policy": CSP, "X-Content-Type-Options": "nosniff",
      "Referrer-Policy": "no-referrer", "Permissions-Policy": "camera=(), microphone=(), geolocation=()", "Cross-Origin-Opener-Policy": "same-origin",
      "Cache-Control": key.startsWith("/assets/") ? "public, max-age=31536000, immutable" : "no-cache" });
    res.end(req.method === "HEAD" ? undefined : f.body);
  }
}
