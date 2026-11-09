// Identity key file rules (NODE-SPEC 2.1): owner-only creation, tightening on upgrade, refusal of unsafe files.
// The POSIX tests run on Linux and macOS, the Windows tests on Windows only (the owner's PC). The ACL decision logic
// (parseAclReport, aclIsOwnerOnly, ownerIsUs) is tested on every OS. The cases mirror P2P-AI-Nodes/CPP/tests/unit.cpp.
import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { chmodSync, chownSync, existsSync, mkdtempSync, readFileSync, rmSync, statSync, symlinkSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { Identity } from "../src/crypto.js";
import { aclIsOwnerOnly, KeyFileError, loadOrCreateSeed, ownerIsUs, parseAclReport, parseSeed, windowsAclReport } from "../src/keyfile.js";

const posix = process.platform !== "win32";
const scratch = () => mkdtempSync(path.join(os.tmpdir(), "p2pnode-ts-key-"));
const A = Buffer.alloc(32, 0xaa);

test("parseSeed is strict", () => {
  assert.deepEqual(parseSeed(Buffer.from("A".repeat(64) + "\r\n \t")), A);
  for (const bad of ["", "a".repeat(62), "a".repeat(66), " " + "a".repeat(64), "g".repeat(64), "aa ".repeat(21) + "a", "a".repeat(63) + "é"]) {
    assert.throws(() => parseSeed(Buffer.from(bad)), (e: any) => e instanceof KeyFileError && e.message.includes("64 hex characters") && (!bad || !e.message.includes(bad)), JSON.stringify(bad));
  }
});

test("ACL rule: only this user, SYSTEM and Administrators may be allowed", () => {
  const me = "S-1-5-21-1-2-3-1001";
  const rep = (aces: string[], owner = me, extra = "") =>
    parseAclReport(`USER ${me}\r\nOWNER ${owner}\r\n${aces.map((a) => "ACE " + a).join("\r\n")}\r\n${extra}`);
  assert.equal(aclIsOwnerOnly(rep([`AccessAllowed ${me}`, "AccessAllowed S-1-5-18"])), true);
  assert.equal(aclIsOwnerOnly(rep([`AccessAllowed ${me}`, "AccessAllowed S-1-5-32-544", "AccessDenied S-1-1-0"])), true);
  assert.equal(aclIsOwnerOnly(rep([])), true); // an empty DACL allows nobody
  assert.equal(aclIsOwnerOnly(rep([`AccessAllowed ${me}`, "AccessAllowed S-1-5-32-545"])), false); // Users
  assert.equal(aclIsOwnerOnly(rep(["AccessAllowed S-1-1-0"])), false); // Everyone
  assert.equal(aclIsOwnerOnly(rep(["AccessAllowedObject"])), false); // other ACE types are unsafe
  assert.equal(aclIsOwnerOnly(rep(["AccessAllowedCallback S-1-5-18"])), false);
  assert.equal(aclIsOwnerOnly(rep([], me, "NULLDACL")), false); // NULL DACL: everyone has access
  assert.equal(ownerIsUs(rep([])), true);
  assert.equal(ownerIsUs(rep([], "S-1-5-32-544")), true); // Administrators (elevated processes)
  assert.equal(ownerIsUs(rep([], "S-1-5-21-9-9-9-500")), false);
  // Fail closed on output the parser doesn't know, and on a missing user SID.
  assert.throws(() => parseAclReport("USER S-1-5-18\nsomething else"), KeyFileError);
  assert.throws(() => parseAclReport("OWNER S-1-5-18"), KeyFileError);
});

test("POSIX: created 0600 and reloaded", { skip: !posix }, () => {
  const d = scratch(), p = path.join(d, "node.key");
  const old = process.umask(0o022); // a typical umask must not widen the file
  let a: Buffer;
  try { a = loadOrCreateSeed(p); } finally { process.umask(old); }
  assert.equal(statSync(p).mode & 0o7777, 0o600);
  const body = readFileSync(p);
  assert.equal(body.length, 65);
  assert.equal(body[64], 0x0a);
  assert.deepEqual(loadOrCreateSeed(p), a);
  rmSync(d, { recursive: true });
});

test("POSIX: tightened when group-readable", { skip: !posix }, () => {
  const d = scratch(), p = path.join(d, "node.key");
  writeFileSync(p, "a".repeat(64) + "\n");
  chmodSync(p, 0o644);
  assert.deepEqual(loadOrCreateSeed(p), A);
  assert.equal(statSync(p).mode & 0o7777, 0o600);
  rmSync(d, { recursive: true });
});

test("POSIX: refused when unsafe and owned by another user", { skip: !posix || process.geteuid?.() !== 0 }, () => {
  const d = scratch(), p = path.join(d, "node.key");
  writeFileSync(p, "a".repeat(64));
  chmodSync(p, 0o644);
  chownSync(p, 65534, -1);
  assert.throws(() => loadOrCreateSeed(p), /owned by another user/);
  assert.equal(statSync(p).mode & 0o7777, 0o644);
  rmSync(d, { recursive: true });
});

test("POSIX: rejects bad files", { skip: !posix }, () => {
  const d = scratch(), p = path.join(d, "node.key");
  for (const body of ["not hex", "a".repeat(62), "a".repeat(400)]) {
    writeFileSync(p, body);
    chmodSync(p, 0o600);
    assert.throws(() => loadOrCreateSeed(p), KeyFileError, body);
  }
  assert.throws(() => loadOrCreateSeed(d), /not a regular file/);
  // SECURITY: a dangling symlink must not make the node create its key at the link target (CWE-59).
  const link = path.join(d, "link.key"), target = path.join(d, "target.key");
  symlinkSync(target, link);
  assert.throws(() => loadOrCreateSeed(link), KeyFileError);
  assert.equal(existsSync(target), false);
  const fifo = path.join(d, "fifo.key");
  try { execFileSync("mkfifo", [fifo]); } catch { /* no mkfifo: skip this part */ }
  if (existsSync(fifo)) assert.throws(() => loadOrCreateSeed(fifo), /not a regular file/); // O_NONBLOCK: no hang
  assert.throws(() => loadOrCreateSeed(path.join(d, "missing", "node.key")), /cannot be created/);
  rmSync(d, { recursive: true });
});

test("Identity.loadOrCreate uses the key file rules", () => {
  const d = scratch(), p = path.join(d, "node.key");
  writeFileSync(p, "a".repeat(64), { mode: 0o600 });
  assert.equal(Identity.loadOrCreate(p).peerId, new Identity(A).peerId);
  rmSync(d, { recursive: true });
});

// ---- Windows ----
const OTHERS = ["S-1-1-0", "S-1-5-32-545", "S-1-5-11"]; // Everyone, Users, Authenticated Users
const readableByOthers = (p: string) => windowsAclReport(p).aces.some((a) => a.type === "AccessAllowed" && OTHERS.includes(a.sid));

test("Windows: created with an owner-only ACL and reloaded", { skip: posix }, () => {
  const d = scratch(), p = path.join(d, "node.key");
  const a = loadOrCreateSeed(p);
  assert.equal(readableByOthers(p), false);
  assert.equal(aclIsOwnerOnly(windowsAclReport(p)), true);
  assert.equal(readFileSync(p).length, 65);
  assert.deepEqual(loadOrCreateSeed(p), a);
  rmSync(d, { recursive: true });
});

test("Windows: tightened when the ACL is inherited or open", { skip: posix }, () => {
  const d = scratch(), p = path.join(d, "node.key");
  writeFileSync(p, "a".repeat(64) + "\n");
  execFileSync("icacls", [p, "/grant", "*S-1-1-0:R"]); // Everyone read, independent of the temp folder's ACL
  assert.equal(readableByOthers(p), true);
  assert.deepEqual(loadOrCreateSeed(p), A);
  assert.equal(readableByOthers(p), false);
  rmSync(d, { recursive: true });
});

test("Windows: rejects bad files", { skip: posix }, () => {
  const d = scratch(), p = path.join(d, "node.key");
  assert.throws(() => loadOrCreateSeed(d), KeyFileError);
  for (const body of ["not hex", "a".repeat(400)]) {
    writeFileSync(p, body);
    assert.throws(() => loadOrCreateSeed(p), KeyFileError, body);
  }
  // SECURITY: a symlink is refused, not followed (CWE-59); creating one needs Developer Mode or admin rights.
  const link = path.join(d, "link.key"), target = path.join(d, "target.key");
  writeFileSync(target, "a".repeat(64));
  let made = true;
  try { symlinkSync(target, link, "file"); } catch { made = false; }
  if (made) assert.throws(() => loadOrCreateSeed(link), /not a regular file/);
  rmSync(d, { recursive: true });
});
