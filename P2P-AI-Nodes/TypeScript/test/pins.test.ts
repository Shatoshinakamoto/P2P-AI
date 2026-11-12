// Gateway certificate pins with backups (src/pins.ts, src/http.ts; NODE-SPEC section 10). Same cases as the Go node's
// TestBackupPins and the Python node's tests/test_pins.py: the accepted and refused forms of `tls.pin_sha256`; any
// listed pin passes against a real TLS server; a list without the server's leaf is refused; and a matching pin never
// replaces the chain check. The server certificate is a throwaway made with the openssl CLI (skipped without it).
import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash, X509Certificate } from "node:crypto";
import { mkdtempSync, readFileSync } from "node:fs";
import https from "node:https";
import os from "node:os";
import path from "node:path";
import { ConfigError, parse } from "../src/config.js";
import { Http } from "../src/http.js";
import { PinError, parsePins } from "../src/pins.js";

const A = "a".repeat(64), B = "b".repeat(64);

test("parsePins forms", () => {
  assert.deepEqual(parsePins(""), []);
  assert.deepEqual(parsePins(undefined), []);
  assert.deepEqual(parsePins(A.toUpperCase()), [A]);
  assert.deepEqual(parsePins(A.match(/../g)!.join(":")), [A]);
  assert.deepEqual(parsePins(`${A}, ${B}`), [A, B]);
  assert.equal(parsePins(Array(4).fill(A).join(",")).length, 4);
  for (const bad of ["bad", `${A},`, `${A},bad`, Array(5).fill(A).join(","), A.slice(1), A + "0", 7])
    assert.throws(() => parsePins(bad), PinError, String(bad));
});

test("config refuses a bad backup pin", () => {
  const base = { node_name: "n", gateway_url: "https://gw.example", gateway_id: "g", gateway_public_key_hex: "a".repeat(64) };
  assert.equal(parse(JSON.stringify({ ...base, tls: { pin_sha256: `${A},${B}` } })).tls.pin_sha256, `${A},${B}`);
  assert.throws(() => parse(JSON.stringify({ ...base, tls: { pin_sha256: `${A},nothex` } })), ConfigError);
});

function haveOpenssl(): boolean {
  try { execFileSync("openssl", ["version"], { stdio: "ignore" }); return true; } catch { return false; }
}

test("backup pins against a TLS server", { skip: !haveOpenssl() && "openssl CLI not installed" }, async () => {
  const d = mkdtempSync(path.join(os.tmpdir(), "pins-"));
  const key = path.join(d, "key.pem"), crt = path.join(d, "crt.pem");
  execFileSync("openssl", ["req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes", "-keyout", key,
    "-out", crt, "-days", "1", "-subj", "/CN=localhost", "-addext", "subjectAltName=DNS:localhost,IP:127.0.0.1"], { stdio: "ignore" });
  const srv = https.createServer({ key: readFileSync(key), cert: readFileSync(crt) }, (_q, r) => {
    r.setHeader("Content-Type", "application/json"); r.end('{"ok":true}');
  });
  await new Promise<void>((res) => srv.listen(0, "127.0.0.1", res));
  const url = `https://127.0.0.1:${(srv.address() as any).port}`;
  const leaf = createHash("sha256").update(new X509Certificate(readFileSync(crt)).raw).digest("hex");
  const colons = leaf.slice(0, 2).toUpperCase() + ":" + leaf.slice(2);
  const other = "0".repeat(64), other2 = "1".repeat(64);
  try {
    for (const [name, pins, trusted, ok] of [
      ["single pin", leaf, true, true],
      ["leaf is the backup", `${other}, ${colons}`, true, true],
      ["leaf is the current one", `${leaf},${other}`, true, true],
      ["leaf not listed", `${other},${other2}`, true, false],
      ["pin matches but the chain is not trusted", leaf, false, false],
    ] as [string, string, boolean, boolean][]) {
      const h = new Http(url, { ca_file: trusted ? crt : "", client_cert_file: "", client_key_file: "", pin_sha256: pins }, 5000);
      if (ok) assert.deepEqual(await h.json("GET", "/"), { ok: true }, name);
      else await assert.rejects(h.json("GET", "/"), Error, name);
    }
  } finally {
    srv.close();
  }
});
