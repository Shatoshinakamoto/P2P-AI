// File: master/registry/src/keytool.ts
// Purpose: key ceremony helper for the master (ADR-032, NIST SP 800-57): make the offline root key, make an online
//   key, sign a certificate for the online key, and make a P2P-AI-Stuns server's registration key and a signed
//   registration (used by the local test run and, in phase 4, by the Stuns package).
// Usage (node dist/registry/src/keytool.js ...):
//   new-key <file>                         new Ed25519 seed (64 hex) in <file>, mode 0600; prints the public key (base64 and hex)
//   pub <file>                             prints the public key of a seed file
//   cert <root-seed-file> <online-pub-b64> <days 1-120> <out-file>
//                                          root-signs the online key's certificate (run on the OFFLINE machine)
//   stuns-register <seed-file> <host> <port> <seq>
//                                          prints a signed registration body for POST /v1/stuns/register
//   verify-list <stuns_list|gateways_list> <root-pub-b64> <file>
//                                          verifies a downloaded list the way an app must; prints the items, exit 1 if refused
// Inputs / trust boundaries: operator arguments (trusted, validated); seed files (secret).
// Security controls: seeds come from the CSPRNG (crypto.randomBytes, CWE-338), are written with O_EXCL and mode 0600
//   (CWE-732, no overwrite of an existing key), and are never printed (CWE-532). Only public keys are printed.
// Dependencies: node:crypto, node:fs (built-ins) and the public protocol helpers.

import { randomBytes } from "node:crypto";
import { openSync, writeSync, closeSync, writeFileSync, readFileSync } from "node:fs";
import { GatewayKey } from "../../protocol/src/index.js";
import { readSeedFile, signOnlineCert, verifyMasterList, ListKind } from "./signed.js";
import { signRegistration } from "./stuns.js";

function die(msg: string): never { console.error(`keytool: ${msg}`); process.exit(2); }

function writeNew(path: string, text: string): void {
  // SECURITY: "wx" fails when the file exists (no silent key replacement); 0600 from creation (CWE-732, CWE-367).
  const fd = openSync(path, "wx", 0o600);
  try { writeSync(fd, text); } finally { closeSync(fd); }
}

const [cmd, ...a] = process.argv.slice(2);
const now = Math.floor(Date.now() / 1000);
switch (cmd) {
  case "new-key": {
    if (a.length !== 1) die("usage: new-key <file>");
    const seed = randomBytes(32);
    try { writeNew(a[0], seed.toString("hex") + "\n"); } catch { die("cannot create the key file (does it already exist?)"); }
    const k = new GatewayKey(seed);
    console.log(JSON.stringify({ public_key: k.publicKey.toString("base64"), public_key_hex: k.publicKey.toString("hex") }));
    break;
  }
  case "pub": {
    if (a.length !== 1) die("usage: pub <file>");
    const k = new GatewayKey(readSeedFile(a[0], "seed file"));
    console.log(JSON.stringify({ public_key: k.publicKey.toString("base64"), public_key_hex: k.publicKey.toString("hex") }));
    break;
  }
  case "cert": {
    if (a.length !== 4) die("usage: cert <root-seed-file> <online-pub-b64> <days> <out-file>");
    const pub = Buffer.from(a[1], "base64");
    if (pub.length !== 32 || pub.toString("base64") !== a[1]) die("the online public key must be 32 bytes of base64");
    const days = Number(a[2]);
    let doc;
    try { doc = signOnlineCert(new GatewayKey(readSeedFile(a[0], "root seed file")), pub, now, days); } catch (e) { die((e as Error).message); }
    writeFileSync(a[3], JSON.stringify(doc, null, 1) + "\n", { mode: 0o644, flag: "wx" }); // public document
    console.log(JSON.stringify({ ok: true, not_after: doc.cert.not_after }));
    break;
  }
  case "stuns-register": {
    if (a.length !== 4) die("usage: stuns-register <seed-file> <host> <port> <seq>");
    console.log(signRegistration(new GatewayKey(readSeedFile(a[0], "seed file")), a[1], Number(a[2]), Number(a[3]), now));
    break;
  }
  case "verify-list": {
    if (a.length !== 3 || (a[0] !== "stuns_list" && a[0] !== "gateways_list")) die("usage: verify-list <stuns_list|gateways_list> <root-pub-b64> <file>");
    const rootPub = Buffer.from(a[1], "base64");
    if (rootPub.length !== 32) die("the root public key must be 32 bytes of base64");
    const r = verifyMasterList(readFileSync(a[2], "utf8"), [rootPub], a[0] as ListKind, now);
    console.log(JSON.stringify(r));
    process.exit(r.ok ? 0 : 1);
  }
  default:
    die("commands: new-key, pub, cert, stuns-register, verify-list");
}
