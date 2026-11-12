// Unit tests for the fs-workspace tools (node --test). Each test gets a fresh temporary
// workspace; hostile inputs (traversal, links, oversized content, case clashes, quota) are
// the main cases.
//
// SECURITY: these tests are the toolkit half of the path and limit checks (CWE-22, CWE-59,
// CWE-400); toolhost_test.go and workspace_tool_test.go cover the Go half.

import assert from "node:assert/strict";
import { lstat, mkdtemp, mkdir, readFile, readdir, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, test } from "node:test";
import { caseClash, checkRel, hasExactName, locate, openSame } from "../paths.mjs";
import { MAX_READ_BYTES, TOOLS, callTool, isWriteTool, validateArgs } from "../tools.mjs";

let root;
const limits = { maxFileBytes: 1 << 20, maxWorkspaceBytes: 4 << 20, maxEntries: 50 };
const ctx = (over = {}) => ({ root, limits, readOnly: false, signal: { aborted: false }, ...over });
const call = (name, args, over) => callTool(name, args, ctx(over));
const rejects = (p, code) => assert.rejects(p, (e) => e.code === code);

beforeEach(async () => {
  root = await mkdtemp(join(tmpdir(), "fsws-"));
  await mkdir(join(root, "src"));
  await writeFile(join(root, "src", "main.go"), "package main\n\nfunc main() {}\n");
  await writeFile(join(root, "README.md"), "# Demo\nhello world\n");
});
afterEach(async () => {
  await rm(root, { recursive: true, force: true });
});

test("manifest: sixteen tools, seven of them are refused in read-only mode", () => {
  assert.deepEqual(TOOLS.map((t) => t.name), ["list_files", "stat_file", "read_file", "search_text", "find_files", "file_info", "extract_text",
    "write_file", "make_directory", "move_path", "delete_path",
    "workspace_snapshot", "workspace_restore", "workspace_snapshots", "workspace_snapshot_drop", "workspace_diff"]);
  assert.deepEqual(TOOLS.filter((t) => isWriteTool(t.name)).map((t) => t.name), ["write_file", "make_directory", "move_path", "delete_path",
    "workspace_snapshot", "workspace_restore", "workspace_snapshot_drop"]);
  for (const t of TOOLS) assert.equal(t.inputSchema.additionalProperties, false);
});

test("paths: canonical and portable only", () => {
  for (const bad of ["/etc/passwd", "../x", "a/../b", "a//b", "./a", "a/.", "a\\b", "C:x", "a:b", "nul.txt", "COM1", "a.", "a ", "x\u0001", "a|b", ".p2p-tmp-1", "x".repeat(256), ""]) {
    assert.throws(() => checkRel(bad), (e) => e.code === "invalid_argument", bad);
  }
  assert.deepEqual(checkRel("src/main.go"), ["src", "main.go"]);
  assert.deepEqual(checkRel("", { allowRoot: true }), []);
  assert.deepEqual(checkRel(".gitignore"), [".gitignore"]);
});

test("arguments: schema allow-list", async () => {
  const read = TOOLS.find((t) => t.name === "read_file").inputSchema;
  assert.throws(() => validateArgs(read, { path: "a", extra: 1 }), /unknown argument extra/);
  assert.throws(() => validateArgs(read, {}), /missing argument path/);
  assert.throws(() => validateArgs(read, { path: 1 }), /invalid argument path/);
  assert.throws(() => validateArgs(read, { path: "a", length: 0 }), /invalid argument length/);
  assert.throws(() => validateArgs(read, { path: "a", length: 1.5 }), /invalid argument length/);
  assert.throws(() => validateArgs(read, { path: "a", length: MAX_READ_BYTES + 1 }), /invalid argument length/);
  assert.doesNotThrow(() => validateArgs(read, { path: "a", length: MAX_READ_BYTES }));
  assert.throws(() => validateArgs(read, { path: "a", encoding: "latin1" }), /invalid argument encoding/);
  assert.throws(() => validateArgs(read, ["a"]), /must be an object/);
  await rejects(call("write_file", { path: "a", text: "x", expected_sha256: "ABC" }), "invalid_argument");
  await rejects(call("nope", {}), "invalid_argument");
});

test("openSame: only the regular file lstat saw", async () => {
  await symlink(join(root, "README.md"), join(root, "ln"));
  for (const name of ["ln", "src"]) {
    const abs = join(root, name);
    await assert.rejects(openSame(abs, await lstat(abs)), (e) => e.code === "failed_precondition" && /not a regular file/.test(e.message), name);
  }
  const abs = join(root, "README.md");
  const fh = await openSame(abs, await lstat(abs));
  await fh.close();
  await assert.rejects(openSame(abs, await lstat(join(root, "src", "main.go"))), (e) => e.code === "failed_precondition" && /changed/.test(e.message));
});

test("list_files: sorted, recursive, links shown not followed, capped", async () => {
  await symlink("/etc", join(root, "etc-link"));
  const flat = await call("list_files", {});
  assert.deepEqual(flat.entries.map((e) => [e.path, e.type]), [["README.md", "file"], ["etc-link", "link"], ["src", "dir"]]);
  const all = await call("list_files", { recursive: true });
  assert.deepEqual(all.entries.map((e) => e.path), ["README.md", "etc-link", "src", "src/main.go"]);
  const capped = await call("list_files", { recursive: true, max_entries: 2 });
  assert.equal(capped.entries.length, 2);
  assert.equal(capped.truncated, true);
  await rejects(call("list_files", { path: "etc-link" }), "failed_precondition");
  await rejects(call("list_files", { path: "etc-link/x" }), "failed_precondition");
  await rejects(call("list_files", { path: "missing" }), "not_found");
});

test("stat_file and read_file: digest, ranges, UTF-8 boundaries, binary", async () => {
  const st = await call("stat_file", { path: "README.md" });
  assert.equal(st.type, "file");
  assert.equal(st.bytes, 19);
  assert.match(st.sha256, /^[0-9a-f]{64}$/);
  const r = await call("read_file", { path: "README.md", offset: 7, length: 5 });
  assert.equal(r.text, "hello");
  assert.equal(r.eof, false);
  // "é" is two bytes: a range ending inside it stops before it.
  await writeFile(join(root, "u.txt"), "aé");
  const cut = await call("read_file", { path: "u.txt", length: 2 });
  assert.equal(cut.text, "a");
  assert.equal(cut.bytes_read, 1);
  await writeFile(join(root, "bin"), Buffer.from([0xff, 0xfe, 0x00]));
  await rejects(call("read_file", { path: "bin" }), "failed_precondition");
  const b = await call("read_file", { path: "bin", encoding: "base64" });
  assert.equal(b.base64, "//4A");
  await rejects(call("read_file", { path: "README.md", offset: 999 }), "invalid_argument");
  await symlink("/etc/hostname", join(root, "leak"));
  await rejects(call("read_file", { path: "leak" }), "failed_precondition");
  const dir = await call("stat_file", { path: "src" });
  assert.equal(dir.type, "dir");
  assert.equal(dir.sha256, undefined);
});

test("search_text: literal, case option, skips binary and links, capped", async () => {
  await writeFile(join(root, "bin"), Buffer.from("hello\0world"));
  await symlink(join(root, "README.md"), join(root, "again"));
  const r = await call("search_text", { query: "hello" });
  assert.deepEqual(r.hits.map((h) => [h.path, h.line, h.column]), [["README.md", 2, 1]]);
  const ci = await call("search_text", { query: "HELLO", case_sensitive: false });
  assert.equal(ci.hits.length, 1);
  const none = await call("search_text", { query: "HELLO" });
  assert.equal(none.hits.length, 0);
  // Regular-expression syntax is plain text.
  const lit = await call("search_text", { query: "(a+)+$" });
  assert.equal(lit.hits.length, 0);
  await writeFile(join(root, "many.txt"), "x\n".repeat(10));
  const capped = await call("search_text", { query: "x", max_results: 3 });
  assert.equal(capped.hits.length, 3);
  assert.equal(capped.truncated, true);
});

test("write_file: atomic create and replace, checks, no temp files left", async () => {
  const w = await call("write_file", { path: "docs/notes.md", text: "notes\n", create_parents: true });
  assert.equal(w.created, true);
  assert.equal(await readFile(join(root, "docs", "notes.md"), "utf8"), "notes\n");
  const st = await call("stat_file", { path: "docs/notes.md" });
  await rejects(call("write_file", { path: "docs/notes.md", text: "x", expected_sha256: "0".repeat(64) }), "failed_precondition");
  const w2 = await call("write_file", { path: "docs/notes.md", text: "v2\n", expected_sha256: st.sha256 });
  assert.equal(w2.created, false);
  await rejects(call("write_file", { path: "docs/notes.md", text: "x", must_not_exist: true }), "already_exists");
  await rejects(call("write_file", { path: "a.bin", base64: "!!!!" }), "invalid_argument");
  await rejects(call("write_file", { path: "a.bin" }), "invalid_argument");
  await rejects(call("write_file", { path: "a.bin", text: "a", base64: "YQ==" }), "invalid_argument");
  await rejects(call("write_file", { path: "src", text: "x" }), "failed_precondition");
  await rejects(call("write_file", { path: "nope/x.txt", text: "x" }), "not_found");
  // A link at the target is never written through.
  await writeFile(join(root, "..", "outside-" + root.slice(-6)), "safe");
  await symlink(join(root, "..", "outside-" + root.slice(-6)), join(root, "out"));
  await rejects(call("write_file", { path: "out", text: "pwned" }), "failed_precondition");
  assert.equal(await readFile(join(root, "..", "outside-" + root.slice(-6)), "utf8"), "safe");
  await rm(join(root, "..", "outside-" + root.slice(-6)));
  await symlink("/tmp", join(root, "tmplink"));
  await rejects(call("write_file", { path: "tmplink/x.txt", text: "x" }), "failed_precondition");
  await rejects(call("write_file", { path: "readme.md", text: "x" }), "already_exists"); // case clash with README.md
  const names = await readdir(join(root, "docs"));
  assert.deepEqual(names, ["notes.md"]);
});

test("write_file: file size, workspace size and file count limits", async () => {
  const small = { maxFileBytes: 10, maxWorkspaceBytes: 60, maxEntries: 3 };
  await rejects(call("write_file", { path: "big", text: "x".repeat(11) }, { limits: small }), "resource_exhausted");
  // Existing files: 19 + 29 bytes; 10 more is fine (58), replacing them by 13 is over (61).
  await call("write_file", { path: "c", text: "x".repeat(10) }, { limits: small });
  await rejects(call("write_file", { path: "d", text: "y" }, { limits: small }), "resource_exhausted"); // a 4th file
  await rejects(call("write_file", { path: "c", text: "x".repeat(13) }, { limits: { ...small, maxFileBytes: 20 } }), "resource_exhausted");
});

test("make_directory, move_path, delete_path", async () => {
  await call("make_directory", { path: "a/b/c", parents: true });
  await rejects(call("make_directory", { path: "a" }), "already_exists");
  await rejects(call("make_directory", { path: "SRC" }), "already_exists");
  await call("write_file", { path: "a/b/c/f.txt", text: "f" });
  const m = await call("move_path", { from: "a/b/c/f.txt", to: "a/g.txt" });
  assert.equal(m.type, "file");
  await rejects(call("move_path", { from: "a", to: "a/b/x" }), "invalid_argument");
  await rejects(call("move_path", { from: "a/g.txt", to: "README.md" }), "already_exists");
  await call("move_path", { from: "a/g.txt", to: "README.md", overwrite: true });
  await rejects(call("move_path", { from: "src", to: "README.md", overwrite: true }), "failed_precondition");
  await call("move_path", { from: "README.md", to: "readme.md" }); // case-only rename is allowed
  await rejects(call("delete_path", { path: "a" }), "failed_precondition");
  const d = await call("delete_path", { path: "a", recursive: true });
  assert.equal(d.removed, 3); // a, a/b, a/b/c
  await symlink("/etc", join(root, "etc-link"));
  await call("delete_path", { path: "etc-link" }); // removes the link, not /etc
  await rejects(call("delete_path", { path: "" }), "invalid_argument");
  const limited = { ...limits, maxEntries: 2 };
  await call("make_directory", { path: "t/u/v", parents: true });
  await rejects(call("delete_path", { path: "t", recursive: true }, { limits: { ...limited, maxEntries: 1 } }), "resource_exhausted");
});

test("read-only mode and cancellation", async () => {
  await rejects(call("write_file", { path: "x", text: "x" }, { readOnly: true }), "permission_denied");
  await rejects(call("delete_path", { path: "README.md" }, { readOnly: true }), "permission_denied");
  await call("list_files", {}, { readOnly: true });
  await rejects(call("search_text", { query: "x" }, { signal: { aborted: true } }), "cancelled");
});

test("names are exact: other spellings never stand for an entry (case-insensitive file systems)", async () => {
  // SECURITY: on NTFS and APFS lstat("readme.md") finds README.md; locate must not (CWE-178).
  // These checks run on any file system; the Windows and macOS runs of this suite also cover
  // the write_file case clash above, where the lookup itself is case-insensitive.
  assert.equal(await hasExactName(root, "README.md"), true);
  assert.equal(await hasExactName(root, "readme.md"), false);
  assert.equal(await hasExactName(root, "src"), true);
  assert.equal(await hasExactName(root, "SRC"), false);
  const found = await locate(root, ["README.md"]);
  assert.ok(found.stat !== null && found.name === "README.md");
  assert.equal((await locate(root, ["readme.md"])).stat, null);
  await rejects(locate(root, ["SRC", "main.go"]), "not_found");
  // SECURITY: names that differ only in Unicode normalization clash too (APFS ignores it, CWE-176).
  await call("write_file", { path: "cafe\u0301.txt", text: "nfd" });
  assert.equal(await caseClash(root, "caf\u00e9.txt"), true);
  assert.equal(await caseClash(root, "CAF\u00c9.TXT"), true);
  assert.equal(await caseClash(root, "cafe.txt"), false);
  await rejects(call("write_file", { path: "caf\u00e9.txt", text: "nfc" }), "already_exists");
  await rejects(call("make_directory", { path: "Caf\u00e9.txt" }), "already_exists");
  assert.equal(await readFile(join(root, "cafe\u0301.txt"), "utf8"), "nfd");
});
