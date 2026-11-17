// Tests for secretFromEnv (src/lib/config.ts): secrets read from <NAME>_FILE (Compose secret files, used by the
// all-in-one volunteer setup's website) or <NAME>; both set is refused; a bad file fails closed without echoing the
// file's content or the value (CWE-526, CWE-532).
import { mkdtempSync, mkdirSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { secretFromEnv } from "@/lib/config";

const dir = mkdtempSync(join(tmpdir(), "secret-file-"));
const file = (name: string, text: string) => { const p = join(dir, name); writeFileSync(p, text); return p; };

describe("secretFromEnv", () => {
  it("reads the file and drops one trailing newline", () => {
    expect(secretFromEnv("K", { K_FILE: file("a", "s3cret-value\n") })).toBe("s3cret-value");
    expect(secretFromEnv("K", { K_FILE: file("b", "two\r\n") })).toBe("two");
  });
  it("falls back to the variable, or empty", () => {
    expect(secretFromEnv("K", { K: "inline" })).toBe("inline");
    expect(secretFromEnv("K", {})).toBe("");
  });
  it("refuses both at once", () => {
    expect(() => secretFromEnv("K", { K: "x", K_FILE: file("c", "y") })).toThrow("set only one of K and K_FILE");
  });
  it("fails closed on a missing, a folder or an oversized file, without the content", () => {
    const big = file("big", "z".repeat(5000));
    const sub = join(dir, "sub"); mkdirSync(sub);
    for (const f of [join(dir, "missing"), sub, big]) {
      let msg = "";
      try { secretFromEnv("K", { K_FILE: f }); } catch (e) { msg = (e as Error).message; }
      expect(msg).toBe("K_FILE must name a readable file of at most 4096 bytes");
      expect(msg).not.toContain("zzz");
    }
  });
});
