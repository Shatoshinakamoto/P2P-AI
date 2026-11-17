// Unit tests for the CSP builder (src/lib/csp.ts): nonce quality and header-injection guard (CWE-79, CWE-113).
import { describe, expect, it } from "vitest";
import { NON_PAGE_CSP, makeNonce, pageCsp } from "@/lib/csp";

describe("content security policy", () => {
  it("makes 128-bit, unique, base64 nonces", () => {
    const seen = new Set<string>();
    for (let i = 0; i < 1000; i++) {
      const n = makeNonce();
      expect(n).toMatch(/^[A-Za-z0-9+/]{22}==$/);
      seen.add(n);
    }
    expect(seen.size).toBe(1000);
  });

  it("production page policy has no unsafe-inline or unsafe-eval for scripts", () => {
    const n = makeNonce();
    const csp = pageCsp(n, false);
    const script = csp.split("; ").find((d) => d.startsWith("script-src "))!;
    expect(script).toBe(`script-src 'self' 'nonce-${n}' 'strict-dynamic'`);
    expect(csp.split("; ").find((d) => d.startsWith("style-src "))).toBe(`style-src 'self' 'nonce-${n}'`);
    expect(csp).toContain("frame-ancestors 'none'");
    expect(csp).toContain("object-src 'none'");
    // SECURITY: no inline style attributes either (ASVS V14.4.3); bars are SVG attributes (components/ui.tsx).
    expect(csp).toContain("style-src-attr 'none'");
    expect(csp).not.toContain("unsafe-inline");
  });

  it("development adds eval and websockets only in dev", () => {
    const csp = pageCsp(makeNonce(), true);
    expect(csp).toContain("'unsafe-eval'");
    expect(csp).toContain("ws:");
  });

  it("rejects a nonce that could inject directives into the header", () => {
    for (const bad of ["", "abc", "AAAAAAAAAAAAAAAAAAAAAA==; script-src *", "AAAAAAAAAAAAAAAAAAAAAA==\r\nX: y", "'unsafe-inline'"]) {
      expect(() => pageCsp(bad, false)).toThrow();
    }
  });

  it("non-page policy denies everything", () => {
    expect(NON_PAGE_CSP).toMatch(/^default-src 'none'/);
  });
});
