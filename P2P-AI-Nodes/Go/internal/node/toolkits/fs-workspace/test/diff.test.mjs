// Unit tests for workspace_diff (fs-workspace 1.4.0, snapshots.mjs and diff.mjs), run with node --test: the change
// list since a snapshot, unified diffs that apply back to the new text, a folder filter, the newest snapshot as the
// default, files listed only, and the hostile and bounded cases (a tampered stored file, an unknown or malformed id,
// a path that leaves the workspace, a link, binary and large files, output and work limits, read-only mode).
//
// SECURITY: these tests cover CWE-22 (ids and paths), CWE-59 (links), NIST SI-7 (stored files are checked before
// they are shown) and CWE-400 (bounded output and work).

import assert from "node:assert/strict";
import { mkdtemp, mkdir, readdir, rm, symlink, unlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, test } from "node:test";
import { editScript, unifiedHunks } from "../diff.mjs";
import { callTool } from "../tools.mjs";

let base;
let root;
let store;
const limits = { maxFileBytes: 1 << 20, maxWorkspaceBytes: 8 << 20, maxEntries: 400 };
const ctx = (over = {}) => ({ root, store, limits, readOnly: false, signal: { aborted: false }, ...over });
const call = (name, args, over) => callTool(name, args, ctx(over));
const rejects = (p, code) => assert.rejects(p, (e) => e.code === code);
const budget = () => ({ steps: 0, max: 20_000_000 });

/**
 * applyHunks applies unified diff hunks (as diff.mjs writes them) to a text, checking every context and removed
 * line, so a test proves the diff is exact.
 */
function applyHunks(oldText, hunks) {
  // Lines as {text, eol}; eol is false only for a last line without a line break.
  const old = oldText === "" ? [] : oldText.split("\n").map((text) => ({ text, eol: true }));
  if (old.length > 0) {
    if (old[old.length - 1].text === "") old.pop();
    else old[old.length - 1].eol = false;
  }
  const out = [];
  let pos = 0;
  const lines = hunks.split("\n");
  if (lines[lines.length - 1] === "") lines.pop();
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i];
    const m = /^@@ -(\d+),(\d+) \+(\d+),(\d+) @@$/.exec(l);
    if (m) {
      const start = Number(m[2]) === 0 ? Number(m[1]) : Number(m[1]) - 1;
      while (pos < start) out.push(old[pos++]);
      continue;
    }
    const eol = lines[i + 1] !== "\\ No newline at end of file";
    if (l[0] === " " || l[0] === "-") {
      assert.equal(old[pos].text, l.slice(1), "context or removed line");
      assert.equal(old[pos].eol, eol, "line break of an old line");
      if (l[0] === " ") out.push(old[pos]);
      pos++;
    } else if (l[0] === "+") {
      out.push({ text: l.slice(1), eol });
    } else if (l !== "\\ No newline at end of file") {
      assert.fail(`unexpected line ${JSON.stringify(l)}`);
    }
  }
  while (pos < old.length) out.push(old[pos++]);
  return out.map((x) => x.text + (x.eol ? "\n" : "")).join("");
}

/** hunksOf strips the two file header lines of a workspace_diff entry. */
const hunksOf = (diff) => diff.split("\n").slice(2).join("\n");

beforeEach(async () => {
  base = await mkdtemp(join(tmpdir(), "fsws-diff-"));
  root = join(base, "prj-1");
  store = join(base, ".snap-prj-1");
  await mkdir(join(root, "src"), { recursive: true });
  await mkdir(join(root, "docs"));
  await writeFile(join(root, "src", "calc.py"), "def add(a, b):\n    return a - b\n\n\ndef sub(a, b):\n    return a - b\n");
  await writeFile(join(root, "src", "util.py"), "def slug(s):\n    return s\n");
  await writeFile(join(root, "docs", "notes.md"), "# Notes\n");
  await writeFile(join(root, "README.md"), "# Demo\n");
});
afterEach(async () => {
  await rm(base, { recursive: true, force: true });
});

test("line diffs are shortest edit scripts, and their hunks apply back to the new text", () => {
  let seed = 7;
  const rnd = () => {
    seed = (seed * 1103515245 + 12345) % 2147483648;
    return seed / 2147483648;
  };
  const lcs = (a, b) => {
    const dp = Array.from({ length: a.length + 1 }, () => new Array(b.length + 1).fill(0));
    for (let i = a.length - 1; i >= 0; i--) for (let j = b.length - 1; j >= 0; j--) dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
    return dp[0][0];
  };
  for (let t = 0; t < 1500; t++) {
    const a = Array.from({ length: Math.floor(rnd() * 25) }, () => "abcd"[Math.floor(rnd() * 4)]);
    const b = Array.from({ length: Math.floor(rnd() * 25) }, () => "abcd"[Math.floor(rnd() * 4)]);
    const ops = editScript(a, b, budget());
    assert.equal(ops.filter((o) => o !== "=").length, a.length + b.length - 2 * lcs(a, b));
    const toText = (lines, final) => (lines.length ? lines.join("\n") + (final ? "\n" : "") : "");
    const oldText = toText(a, rnd() < 0.8);
    const newText = toText(b, rnd() < 0.8);
    const h = unifiedHunks(oldText, newText, budget());
    assert.equal(applyHunks(oldText, h.text), newText, JSON.stringify({ oldText, newText, h }));
    if (oldText === newText) assert.equal(h.text, "");
  }
  // A final line break that appears or goes is a change of the last line.
  assert.equal(unifiedHunks("a", "a\n", budget()).text, "@@ -1,1 +1,1 @@\n-a\n\\ No newline at end of file\n+a\n");
  assert.equal(unifiedHunks("", "x\n", budget()).text, "@@ -0,0 +1,1 @@\n+x\n");
});

test("work is bounded: over the step budget the middle becomes one block, still exact", () => {
  const a = Array.from({ length: 3000 }, (_, i) => `line ${i}`);
  const b = a.map((l, i) => (i % 2 ? l + " changed" : l));
  const tight = { steps: 0, max: 50_000 };
  const ops = editScript(a, b, tight);
  assert.ok(tight.steps < 200_000, `steps ${tight.steps}`);
  // Fallback: every middle line removed and added (not shortest, but correct).
  assert.equal(ops.filter((o) => o === "-").length, ops.filter((o) => o === "+").length);
  const oldText = a.join("\n") + "\n";
  const newText = b.join("\n") + "\n";
  assert.equal(applyHunks(oldText, unifiedHunks(oldText, newText, { steps: 0, max: 50_000 }).text), newText);
  // Over MAX_EDITS: also one block, without running the search to the end.
  const c = Array.from({ length: 2500 }, (_, i) => `x${i}`);
  const d = Array.from({ length: 2500 }, (_, i) => `y${i}`);
  const big = budget();
  assert.equal(editScript(c, d, big).length, 5000);
});

test("changes since a snapshot: added, modified and deleted files with diffs that apply", async () => {
  const snap = await call("workspace_snapshot", { label: "before fix" });
  const oldCalc = "def add(a, b):\n    return a - b\n\n\ndef sub(a, b):\n    return a - b\n";
  const newCalc = "def add(a, b):\n    return a + b\n\n\ndef sub(a, b):\n    return a - b\n";
  await writeFile(join(root, "src", "calc.py"), newCalc);
  await writeFile(join(root, "src", "new.py"), "X = 1\n");
  await unlink(join(root, "docs", "notes.md"));
  // Same size, other content: found by its hash.
  await writeFile(join(root, "README.md"), "# Dema\n");
  const d = await call("workspace_diff", {});
  assert.equal(d.snapshot_id, snap.snapshot_id);
  assert.equal(d.label, "before fix");
  assert.deepEqual([d.added, d.modified, d.deleted, d.unchanged, d.truncated], [1, 2, 1, 1, false]);
  assert.deepEqual(d.files.map((f) => `${f.change} ${f.path}`), ["modified README.md", "deleted docs/notes.md", "modified src/calc.py", "added src/new.py"]);
  const calc = d.files.find((f) => f.path === "src/calc.py");
  assert.equal(calc.diff, "--- a/src/calc.py\n+++ b/src/calc.py\n@@ -1,5 +1,5 @@\n def add(a, b):\n-    return a - b\n+    return a + b\n \n \n def sub(a, b):\n");
  assert.equal(applyHunks(oldCalc, hunksOf(calc.diff)), newCalc);
  assert.deepEqual([calc.lines_added, calc.lines_removed, calc.size_before, calc.size_after], [1, 1, oldCalc.length, newCalc.length]);
  const added = d.files.find((f) => f.path === "src/new.py");
  assert.equal(added.diff, "--- /dev/null\n+++ b/src/new.py\n@@ -0,0 +1,1 @@\n+X = 1\n");
  const deleted = d.files.find((f) => f.change === "deleted");
  assert.equal(deleted.diff, undefined);
  assert.equal(deleted.size_before, "# Notes\n".length);
  assert.equal(d.diff_chars, d.files.reduce((n, f) => n + (f.diff ?? "").length, 0));
  // Nothing changed by the call itself.
  assert.deepEqual((await readdir(join(root, "src"))).sort(), ["calc.py", "new.py", "util.py"]);
});

test("folder filter, files only, max_files, explicit and default snapshot", async () => {
  const first = await call("workspace_snapshot", {});
  await writeFile(join(root, "src", "util.py"), "def slug(s):\n    return s.lower()\n");
  await writeFile(join(root, "docs", "notes.md"), "# Notes\nmore\n");
  const src = await call("workspace_diff", { path: "src" });
  assert.deepEqual(src.files.map((f) => f.path), ["src/util.py"]);
  assert.equal(src.path, "src");
  assert.equal(src.unchanged, 1);
  const one = await call("workspace_diff", { path: "src/util.py" });
  assert.deepEqual(one.files.map((f) => f.path), ["src/util.py"]);
  const list = await call("workspace_diff", { diff: false });
  assert.ok(list.files.every((f) => f.diff === undefined && f.diff_omitted === "not_requested"));
  const cut = await call("workspace_diff", { max_files: 1 });
  assert.equal(cut.files.length, 1);
  assert.equal(cut.truncated, true);
  assert.equal(cut.modified, 2);
  // A second snapshot: by id, the first one still shows both changes; the newest shows none.
  await new Promise((r) => setTimeout(r, 1100)); // creation times are whole seconds
  const second = await call("workspace_snapshot", {});
  assert.equal((await call("workspace_diff", { snapshot_id: first.snapshot_id })).modified, 2);
  const latest = await call("workspace_diff", {});
  assert.equal(latest.snapshot_id, second.snapshot_id);
  assert.deepEqual([latest.added, latest.modified, latest.deleted, latest.files.length], [0, 0, 0, 0]);
});

test("binary, large and non-UTF-8 files are listed without a diff; output is bounded", async () => {
  // Named to sort before the generated files: once the output limit is reached, files are not read any more.
  await writeFile(join(root, "a-img.bin"), Buffer.from([1, 0, 2, 3]));
  await writeFile(join(root, "a-latin1.txt"), Buffer.from([0x63, 0x61, 0x66, 0xe9, 0x0a]));
  await call("workspace_snapshot", {});
  await writeFile(join(root, "a-img.bin"), Buffer.from([1, 0, 2, 4]));
  await writeFile(join(root, "a-latin1.txt"), Buffer.from([0x74, 0x65, 0xe9, 0x0a]));
  await writeFile(join(root, "big.txt"), "x".repeat(300 * 1024));
  // Many changed text files: the diff text stops at the call's limit and the rest are listed without one.
  for (let i = 0; i < 12; i++) await writeFile(join(root, `gen${String(i).padStart(2, "0")}.txt`), `${"line\n".repeat(600)}`);
  const d = await call("workspace_diff", {});
  const by = Object.fromEntries(d.files.map((f) => [f.path, f]));
  assert.equal(by["a-img.bin"].diff_omitted, "binary");
  assert.equal(by["a-latin1.txt"].diff_omitted, "binary");
  assert.equal(by["big.txt"].diff_omitted, "too_large");
  assert.ok(d.diff_chars <= 24 * 1024, `diff_chars ${d.diff_chars}`);
  assert.ok(d.files.some((f) => f.diff_truncated === true));
  assert.ok(d.files.some((f) => f.diff_omitted === "output_limit"));
  for (const f of d.files) if (f.diff) assert.ok(f.diff.length <= 8 * 1024 && f.diff.endsWith("\n"));
});

test("hostile cases: no snapshot, unknown or malformed ids, bad paths, links, a tampered stored file, read-only", async (t) => {
  await rejects(call("workspace_diff", {}), "not_found");
  const snap = await call("workspace_snapshot", {});
  await rejects(call("workspace_diff", { snapshot_id: "0123456789abcdef" }), "not_found");
  for (const id of ["../../etc/passwd", "0123", "ZZZZZZZZZZZZZZZZ", 5]) await rejects(call("workspace_diff", { snapshot_id: id }), "invalid_argument");
  for (const p of ["../x", "/etc", "a\\b", "src/../.."]) await rejects(call("workspace_diff", { path: p }), "invalid_argument");
  await rejects(call("workspace_diff", { max_files: 0 }), "invalid_argument");
  await rejects(call("workspace_diff", { max_files: 201 }), "invalid_argument");
  await rejects(call("workspace_diff", { other: 1 }), "invalid_argument");
  // Read-only mode: allowed, it changes nothing.
  assert.equal((await call("workspace_diff", {}, { readOnly: true })).modified, 0);
  // A link in the workspace is never followed or listed as a file.
  try {
    await symlink(join(base, "outside.txt"), join(root, "link.txt"));
    await writeFile(join(base, "outside.txt"), "secret\n");
    const d = await call("workspace_diff", {});
    assert.ok(!d.files.some((f) => f.path === "link.txt"));
    assert.ok(!JSON.stringify(d).includes("secret"));
  } catch (e) {
    if (e && e.code === "EPERM") t.diagnostic("symlinks not permitted here");
    else throw e;
  }
  // SECURITY: a stored file that no longer matches its manifest entry is refused, never shown (NIST SI-7).
  await writeFile(join(root, "src", "util.py"), "def slug(s):\n    return s.strip()\n");
  await writeFile(join(store, snap.snapshot_id, "files", "src", "util.py"), "def slug(s):\n    return 'x'\n");
  await rejects(call("workspace_diff", {}), "failed_precondition");
  // Cancellation stops the call.
  await rejects(call("workspace_diff", {}, { signal: { aborted: true } }), "cancelled");
});
