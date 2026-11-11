// Unit tests for the snapshot tools of the fs-workspace toolkit (node --test): a snapshot and
// its restore, the slot limit, drop, and the hostile cases (a link in the workspace, a damaged
// or tampered snapshot, an id that tries to leave the store, read-only mode, cancellation).
//
// SECURITY: these tests cover CWE-22 (store and manifest paths), CWE-59 (links), CWE-354 /
// NIST SI-7 (a damaged snapshot is never applied) and CWE-400 (slot and size limits).

import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { lstat, mkdtemp, mkdir, readFile, readdir, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, test } from "node:test";
import { MAX_SNAPSHOTS, manifestDigest } from "../snapshots.mjs";
import { callTool } from "../tools.mjs";

let base;
let root;
let store;
const limits = { maxFileBytes: 1 << 20, maxWorkspaceBytes: 4 << 20, maxEntries: 50 };
const ctx = (over = {}) => ({ root, store, limits, readOnly: false, signal: { aborted: false }, ...over });
const call = (name, args, over) => callTool(name, args, ctx(over));
const rejects = (p, code) => assert.rejects(p, (e) => e.code === code);
const sha = (s) => createHash("sha256").update(s).digest("hex");

/** tree lists the workspace as {relative path: content, "dir/": null}. */
async function tree(dir = root, rel = "") {
  const out = {};
  for (const n of (await readdir(dir)).sort()) {
    const st = await lstat(join(dir, n));
    const p = rel ? `${rel}/${n}` : n;
    if (st.isDirectory()) {
      out[`${p}/`] = null;
      Object.assign(out, await tree(join(dir, n), p));
    } else if (st.isSymbolicLink()) {
      out[p] = "<link>";
    } else {
      out[p] = await readFile(join(dir, n), "utf8");
    }
  }
  return out;
}

beforeEach(async () => {
  base = await mkdtemp(join(tmpdir(), "fsws-snap-"));
  root = join(base, "prj-1");
  store = join(base, ".snap-prj-1");
  await mkdir(join(root, "src"), { recursive: true });
  await mkdir(join(root, "empty"));
  await writeFile(join(root, "src", "main.go"), "package main\n");
  await writeFile(join(root, "README.md"), "# Demo\n");
});
afterEach(async () => {
  await rm(base, { recursive: true, force: true });
});

test("snapshot then restore brings back content, deletions and empty folders", async () => {
  const before = await tree();
  const snap = await call("workspace_snapshot", { label: "before\u0007refactor" });
  assert.match(snap.snapshot_id, /^[0-9a-f]{16}$/);
  assert.deepEqual([snap.files, snap.bytes, snap.skipped, snap.kept, snap.max], [2, 20, 0, 1, MAX_SNAPSHOTS]);
  // The digest is the workspace-sync formula over the sorted file list.
  assert.equal(snap.manifest_sha256, manifestDigest([
    { path: "README.md", size: 7, sha256: sha("# Demo\n") },
    { path: "src/main.go", size: 13, sha256: sha("package main\n") },
  ]));
  // Nothing was written into the workspace.
  assert.deepEqual(await tree(), before);

  await call("write_file", { path: "src/main.go", text: "broken" });
  await call("write_file", { path: "new/deep/file.txt", text: "x", create_parents: true });
  await call("delete_path", { path: "README.md" });
  await call("delete_path", { path: "empty" });
  // A file where a folder was, and a folder where a file was.
  await call("delete_path", { path: "src", recursive: true });
  await call("write_file", { path: "src", text: "now a file" });

  const res = await call("workspace_restore", { snapshot_id: snap.snapshot_id });
  assert.equal(res.manifest_sha256, snap.manifest_sha256);
  assert.deepEqual(await tree(), before);
  assert.equal(res.restored, 2);
  // Restoring again changes nothing.
  const again = await call("workspace_restore", { snapshot_id: snap.snapshot_id });
  assert.deepEqual([again.restored, again.removed, again.unchanged], [0, 0, 2]);

  const list = await call("workspace_snapshots", {});
  assert.equal(list.snapshots.length, 1);
  assert.equal(list.snapshots[0].label, "before refactor"); // the control character is gone
  assert.equal(list.snapshots[0].manifest_sha256, snap.manifest_sha256);
});

test("links are not copied, and a restore removes them without following them", async (t) => {
  const outside = join(base, "outside.txt");
  await writeFile(outside, "secret");
  try {
    await symlink(outside, join(root, "link"));
  } catch {
    t.skip("symbolic links are not available here");
    return;
  }
  const snap = await call("workspace_snapshot", {});
  assert.deepEqual([snap.files, snap.skipped], [2, 1]);
  const dir = join(store, snap.snapshot_id, "files");
  assert.deepEqual((await readdir(dir)).sort(), ["README.md", "empty", "src"]);
  const res = await call("workspace_restore", { snapshot_id: snap.snapshot_id });
  assert.equal(res.removed, 1);
  assert.equal((await tree()).link, undefined);
  assert.equal(await readFile(outside, "utf8"), "secret"); // the target is untouched
});

test("at most MAX_SNAPSHOTS: a further one is refused, drop makes room", async () => {
  const ids = [];
  for (let i = 0; i < MAX_SNAPSHOTS; i++) ids.push((await call("workspace_snapshot", { label: `n${i}` })).snapshot_id);
  await rejects(call("workspace_snapshot", {}), "resource_exhausted");
  assert.equal((await call("workspace_snapshots", {})).snapshots.length, MAX_SNAPSHOTS);
  await rejects(call("workspace_snapshot_drop", {}), "invalid_argument");
  await rejects(call("workspace_snapshot_drop", { snapshot_id: ids[0], all: true }), "invalid_argument");
  await rejects(call("workspace_snapshot_drop", { snapshot_id: "0".repeat(16) }), "not_found");
  assert.deepEqual(await call("workspace_snapshot_drop", { snapshot_id: ids[0] }), { dropped: [ids[0]], kept: MAX_SNAPSHOTS - 1 });
  await rejects(call("workspace_restore", { snapshot_id: ids[0] }), "not_found");
  await call("workspace_snapshot", {});
  const all = await call("workspace_snapshot_drop", { all: true });
  assert.deepEqual([all.dropped.length, all.kept], [MAX_SNAPSHOTS, 0]);
  // The store folder goes with its last snapshot.
  assert.equal((await readdir(base)).includes(".snap-prj-1"), false);
  assert.deepEqual(await call("workspace_snapshots", {}), { snapshots: [], max: MAX_SNAPSHOTS });
  assert.deepEqual(await call("workspace_snapshot_drop", { all: true }), { dropped: [], kept: 0 });
});

test("a damaged or tampered snapshot is refused and the workspace stays as it is", async () => {
  const snap = await call("workspace_snapshot", {});
  await call("write_file", { path: "README.md", text: "changed" });
  const after = await tree();
  const dir = join(store, snap.snapshot_id);
  const manifestPath = join(dir, "manifest.json");
  const good = await readFile(manifestPath, "utf8");

  // 1. A stored file was changed.
  await writeFile(join(dir, "files", "src", "main.go"), "package evil\n");
  await rejects(call("workspace_restore", { snapshot_id: snap.snapshot_id }), "failed_precondition");
  assert.deepEqual(await tree(), after);
  await writeFile(join(dir, "files", "src", "main.go"), "package main\n");

  // 2. The manifest names a path outside the workspace (CWE-22), or disagrees with the digest.
  for (const path of ["../escape.txt", "/etc/passwd", "src/../../x", "README.md"]) {
    const m = JSON.parse(good);
    m.files[0] = [path, 1, sha("x")];
    await rm(manifestPath);
    await writeFile(manifestPath, JSON.stringify(m));
    await rejects(call("workspace_restore", { snapshot_id: snap.snapshot_id }), "failed_precondition");
    assert.deepEqual(await tree(), after);
  }
  assert.equal((await readdir(base)).includes("escape.txt"), false);

  // 3. Not JSON at all; then no manifest.
  await rm(manifestPath);
  await writeFile(manifestPath, "{");
  await rejects(call("workspace_restore", { snapshot_id: snap.snapshot_id }), "failed_precondition");
  await rm(manifestPath);
  await rejects(call("workspace_restore", { snapshot_id: snap.snapshot_id }), "failed_precondition");
  assert.deepEqual(await tree(), after);

  // With the manifest back, the restore works.
  await writeFile(manifestPath, good);
  await call("workspace_restore", { snapshot_id: snap.snapshot_id });
  assert.equal((await tree())["README.md"], "# Demo\n");

  // A snapshot without readable info still uses a slot, is listed as damaged and can be dropped.
  await rm(join(dir, "info.json"));
  assert.deepEqual((await call("workspace_snapshots", {})).snapshots, [{ snapshot_id: snap.snapshot_id, damaged: true }]);
  await rejects(call("workspace_restore", { snapshot_id: snap.snapshot_id }), "failed_precondition");
  assert.deepEqual((await call("workspace_snapshot_drop", { snapshot_id: snap.snapshot_id })).dropped, [snap.snapshot_id]);
});

test("ids are a fixed pattern; read-only mode, limits and cancellation", async () => {
  for (const id of ["../prj-1", "..", "ABCDEF0123456789", "0123456789abcde", "0123456789abcdef0", ""]) {
    await rejects(call("workspace_restore", { snapshot_id: id }), "invalid_argument");
    await rejects(call("workspace_snapshot_drop", { snapshot_id: id }), "invalid_argument");
  }
  await rejects(call("workspace_snapshot", { label: "x".repeat(81) }), "invalid_argument");
  await rejects(call("workspace_snapshot", { extra: 1 }), "invalid_argument");

  // Read-only nodes keep no snapshots and restore nothing; listing is allowed.
  for (const name of ["workspace_snapshot", "workspace_snapshot_drop"]) await rejects(call(name, {}, { readOnly: true }), "permission_denied");
  await rejects(call("workspace_restore", { snapshot_id: "0".repeat(16) }, { readOnly: true }), "permission_denied");
  assert.deepEqual(await call("workspace_snapshots", {}, { readOnly: true }), { snapshots: [], max: MAX_SNAPSHOTS });

  // Without a store from the supervisor the tools fail closed.
  await rejects(call("workspace_snapshot", {}, { store: undefined }), "internal");

  // Limits: more files or bytes than the workspace may hold are refused, and nothing is kept.
  await rejects(call("workspace_snapshot", {}, { limits: { ...limits, maxEntries: 1 } }), "resource_exhausted");
  await rejects(call("workspace_snapshot", {}, { limits: { ...limits, maxWorkspaceBytes: 10 } }), "resource_exhausted");
  await rejects(call("workspace_snapshot", {}, { signal: { aborted: true } }), "cancelled");
  assert.deepEqual((await call("workspace_snapshots", {})).snapshots, []);
  // A snapshot that was never completed is removed by the next call.
  await mkdir(join(store, ".new-0123456789abcdef", "files"), { recursive: true });
  await call("workspace_snapshot", {});
  assert.equal((await readdir(store)).some((n) => n.startsWith(".new-")), false);
});
