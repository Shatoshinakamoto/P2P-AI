// snapshots.mjs - workspace snapshots for the fs-workspace toolkit (version 1.3.0; guide
// docs/features/workspace-snapshots.md).
//
// Purpose: a coding agent (or the gateway's Autopilot) saves the whole workspace before a risky
// change and puts it back when the change did not work: workspace_snapshot, workspace_restore,
// workspace_snapshots and workspace_snapshot_drop. tools.mjs holds the manifest entries and
// calls the four handlers exported here.
//
// Where snapshots live: in the snapshot store of the workspace, a folder next to it under the
// node's workspace root (".snap-<workspace id>", set by server.mjs as ctx.store), never inside
// the workspace. So a snapshot is not listed, searched, sent to the sandbox or collected as a
// change. Layout:
//
//   <store>/<16 hex id>/info.json       {v, snapshot_id, created_at, label, files, bytes, manifest_sha256}
//   <store>/<16 hex id>/manifest.json   {v, files: [[path, size, sha256], ...], dirs: [path, ...]}
//   <store>/<16 hex id>/files/<path>    a copy of every regular file
//   <store>/.new-<id>/                  a snapshot being written (renamed when complete)
//
// Inputs / trust boundaries: the arguments are untrusted (written by a model) and were checked
// against the schema by tools.mjs. The store is the node's own data, but it is read back
// defensively: a snapshot is verified completely before one byte of the workspace changes.
//
// SECURITY controls:
//   - Confinement: the store path comes from the supervisor, never from an argument; the only
//     caller-chosen value that reaches a path is the snapshot id, a fixed 16-hex pattern
//     (CWE-22). Workspace paths in a stored manifest pass checkRel again before use.
//   - No link is followed: the walk uses lstat, files are opened with O_NOFOLLOW and compared
//     with what lstat saw (openSame), links in the workspace are not copied (CWE-59, CWE-367).
//   - Integrity: restore recomputes the manifest digest and the SHA-256 of every stored file
//     first; a damaged snapshot is refused and the workspace is left as it is (NIST SI-7,
//     CWE-354).
//   - Bounded: at most MAX_SNAPSHOTS per workspace (a further one is refused, never silently
//     dropping an older one), each within the workspace's own file and byte limits; bounded
//     walk depth and entry count; bounded manifest size (CWE-400, CWE-770).
//   - Atomic steps: a snapshot becomes visible by one rename; restored files are written to a
//     temporary file and renamed, so no half-written file is ever left (CWE-362).
//   - Results and errors carry workspace-relative data and fixed messages only (CWE-209).
//
// Dependencies: Node.js built-ins only (node:crypto, node:fs, node:fs/promises, node:path).

import { createHash, randomBytes } from "node:crypto";
import { constants as fsc } from "node:fs";
import { mkdir, open, readdir, rename, rm, rmdir, unlink } from "node:fs/promises";
import { join } from "node:path";
import { DEFAULT_STEP_BUDGET, unifiedHunks } from "./diff.mjs";
import { TEMP_PREFIX, ToolError, checkRel, lstatOrNull, mapFsError, openSame } from "./paths.mjs";

/** Most snapshots kept for one workspace. */
export const MAX_SNAPSHOTS = 4;
/** Deepest folder nesting a snapshot covers. */
const MAX_DEPTH = 64;
/** Largest manifest.json and info.json read back. */
const MAX_MANIFEST_BYTES = 32 * 1024 * 1024;
const MAX_INFO_BYTES = 4096;
/** Longest label kept with a snapshot. */
export const MAX_LABEL_CHARS = 80;

const ID_RE = /^[0-9a-f]{16}$/;
const SHA_RE = /^[0-9a-f]{64}$/;

const damaged = () => new ToolError("failed_precondition", "the snapshot is damaged and was not applied");

function checkAbort(ctx) {
  if (ctx.signal.aborted) throw new ToolError("cancelled", "the call was cancelled");
}

/**
 * manifestDigest is the digest the gateway and the Go node compute for a copy (workspace sync):
 * SHA-256 over path, sha256 and decimal size of every file, each followed by a newline, in
 * path order. Right after a sync a snapshot's digest therefore equals the copy's.
 * @param {Array<{path: string, size: number, sha256: string}>} files sorted by byPath
 * @returns {string} hex digest
 */
export function manifestDigest(files) {
  const h = createHash("sha256");
  for (const f of files) h.update(`${f.path}\n${f.sha256}\n${f.size}\n`);
  return h.digest("hex");
}

/** byPath orders paths by their UTF-8 bytes, as Go's string comparison does. */
function byPath(a, b) {
  return Buffer.compare(Buffer.from(a.path, "utf8"), Buffer.from(b.path, "utf8"));
}

/**
 * scan lists the workspace without following links.
 *
 * @param {string} root absolute workspace folder
 * @param {object} ctx call context (limits, signal)
 * @returns {Promise<{files: Array<{path: string, abs: string, st: import("node:fs").Stats}>,
 *   dirs: Array<{path: string, abs: string}>, other: Array<{path: string, abs: string}>}>}
 *   files: regular files; dirs: folders, parents before children; other: everything a
 *   snapshot does not hold (links, special files, temporary files, names that are not portable)
 * @throws {ToolError} resource_exhausted for a tree too large or too deep
 *
 * SECURITY: lstat only (CWE-59); the entry count and depth are capped (CWE-400).
 */
async function scan(root, ctx) {
  const out = { files: [], dirs: [], other: [] };
  let entries = 0;
  const walk = async (absDir, relDir, depth) => {
    checkAbort(ctx);
    let names;
    try {
      names = await readdir(absDir);
    } catch (e) {
      throw mapFsError(e);
    }
    names.sort();
    for (const n of names) {
      if (++entries > ctx.limits.maxEntries * 4) {
        throw new ToolError("resource_exhausted", "the workspace has too many entries");
      }
      const abs = join(absDir, n);
      const rel = relDir ? `${relDir}/${n}` : n;
      const st = await lstatOrNull(abs);
      if (st === null) continue; // removed meanwhile
      let portable = !n.startsWith(TEMP_PREFIX);
      if (portable) {
        try {
          checkRel(rel);
        } catch {
          portable = false;
        }
      }
      if (!portable || (!st.isFile() && !st.isDirectory())) {
        out.other.push({ path: rel, abs });
      } else if (st.isFile()) {
        out.files.push({ path: rel, abs, st });
      } else {
        if (depth >= MAX_DEPTH) throw new ToolError("resource_exhausted", "the workspace is nested too deeply");
        out.dirs.push({ path: rel, abs });
        await walk(abs, rel, depth + 1);
      }
    }
  };
  await walk(root, "", 0);
  return out;
}

/**
 * copyHashed copies an open file to a new file and returns its size and SHA-256.
 *
 * @param {import("node:fs/promises").FileHandle} src open source (closed by the caller)
 * @param {string} dst absolute target, which must not exist
 * @param {boolean} sync flush the target to disk before returning
 * @returns {Promise<{size: number, sha256: string}>}
 *
 * SECURITY: the target is created exclusively, owner-only, never through a link (CWE-59, CWE-732).
 */
async function copyHashed(src, dst, sync) {
  const flags = fsc.O_WRONLY | fsc.O_CREAT | fsc.O_EXCL | (fsc.O_NOFOLLOW ?? 0);
  const out = await open(dst, flags, 0o600);
  const h = createHash("sha256");
  const buf = Buffer.allocUnsafe(64 * 1024);
  let size = 0;
  try {
    for (;;) {
      const { bytesRead } = await src.read(buf, 0, buf.length, null);
      if (bytesRead === 0) break;
      size += bytesRead;
      h.update(buf.subarray(0, bytesRead));
      await out.write(buf, 0, bytesRead);
    }
    if (sync) await out.datasync();
  } finally {
    await out.close();
  }
  return { size, sha256: h.digest("hex") };
}

/** hashFile returns the SHA-256 of an open file. */
async function hashFile(fh) {
  const h = createHash("sha256");
  const buf = Buffer.allocUnsafe(64 * 1024);
  for (;;) {
    const { bytesRead } = await fh.read(buf, 0, buf.length, null);
    if (bytesRead === 0) break;
    h.update(buf.subarray(0, bytesRead));
  }
  return h.digest("hex");
}

/** writeNew writes a small new file and flushes it. */
async function writeNew(abs, text) {
  const fh = await open(abs, fsc.O_WRONLY | fsc.O_CREAT | fsc.O_EXCL | (fsc.O_NOFOLLOW ?? 0), 0o600);
  try {
    await fh.writeFile(text);
    await fh.datasync();
  } finally {
    await fh.close();
  }
}

/**
 * readSmall reads a regular file of at most max bytes as text; null when it is missing, not a
 * regular file or larger.
 */
async function readSmall(abs, max) {
  const st = await lstatOrNull(abs);
  if (st === null || !st.isFile() || st.size > max) return null;
  let fh;
  try {
    fh = await openSame(abs, st);
  } catch {
    return null;
  }
  try {
    return (await fh.readFile()).toString("utf8");
  } finally {
    await fh.close();
  }
}

/**
 * storeDir returns the workspace's snapshot store.
 * @param {object} ctx call context; ctx.store is set by server.mjs
 * @param {boolean} create make the folder when it is missing
 * @returns {Promise<string | null>} the folder, or null when it does not exist and create is false
 */
async function storeDir(ctx, create) {
  if (typeof ctx.store !== "string" || ctx.store === "") {
    throw new ToolError("internal", "snapshots are not available for this workspace");
  }
  let st = await lstatOrNull(ctx.store);
  if (st === null) {
    if (!create) return null;
    try {
      await mkdir(ctx.store, { mode: 0o700 });
    } catch (e) {
      throw mapFsError(e);
    }
    st = await lstatOrNull(ctx.store);
  }
  // SECURITY: a link standing in for the store is refused (CWE-59).
  if (st === null || !st.isDirectory()) throw new ToolError("failed_precondition", "the snapshot store is not a folder");
  return ctx.store;
}

/** isSafeCount reports whether v is a non-negative safe integer. */
const isSafeCount = (v) => typeof v === "number" && Number.isSafeInteger(v) && v >= 0;

/**
 * readInfo reads a snapshot's info.json.
 * @returns {Promise<object | null>} the checked fields, or null when it is missing or invalid
 */
async function readInfo(dir, id) {
  const text = await readSmall(join(dir, "info.json"), MAX_INFO_BYTES);
  if (text === null) return null;
  let v;
  try {
    v = JSON.parse(text);
  } catch {
    return null;
  }
  if (v === null || typeof v !== "object" || Array.isArray(v) || v.v !== 1 || v.snapshot_id !== id) return null;
  if (!isSafeCount(v.created_at) || !isSafeCount(v.files) || !isSafeCount(v.bytes)) return null;
  if (typeof v.label !== "string" || v.label.length > MAX_LABEL_CHARS) return null;
  if (typeof v.manifest_sha256 !== "string" || !SHA_RE.test(v.manifest_sha256)) return null;
  return { snapshot_id: id, created_at: v.created_at, label: v.label, files: v.files, bytes: v.bytes, manifest_sha256: v.manifest_sha256 };
}

/**
 * listSnapshots returns the complete snapshots of a store, oldest first. A snapshot whose
 * info cannot be read is listed as {snapshot_id, damaged: true}: it still uses a slot and can
 * be dropped.
 */
async function listSnapshots(store) {
  let names;
  try {
    names = await readdir(store);
  } catch (e) {
    throw mapFsError(e);
  }
  const out = [];
  for (const n of names) {
    if (!ID_RE.test(n)) continue;
    const st = await lstatOrNull(join(store, n));
    if (st === null || !st.isDirectory()) continue;
    out.push((await readInfo(join(store, n), n)) ?? { snapshot_id: n, damaged: true });
  }
  out.sort((a, b) => (a.created_at ?? 0) - (b.created_at ?? 0) || (a.snapshot_id < b.snapshot_id ? -1 : 1));
  return out;
}

/** cleanPartial removes snapshots that were never completed (a crash or a cancelled call). */
async function cleanPartial(store) {
  let names;
  try {
    names = await readdir(store);
  } catch (e) {
    throw mapFsError(e);
  }
  for (const n of names) {
    if (n.startsWith(".new-")) await rm(join(store, n), { recursive: true, force: true }).catch(() => {});
  }
}

/**
 * snapshotCreate handles workspace_snapshot: copy every regular file and remember the folders.
 *
 * @param {{label?: string}} args checked arguments
 * @param {object} ctx call context (root, store, limits, signal)
 * @returns {Promise<{snapshot_id: string, manifest_sha256: string, files: number, bytes: number,
 *   skipped: number, kept: number, max: number}>} skipped counts entries a snapshot does not hold
 * @throws {ToolError} resource_exhausted when MAX_SNAPSHOTS exist or the tree exceeds the limits
 */
export async function snapshotCreate(args, ctx) {
  const store = await storeDir(ctx, true);
  await cleanPartial(store);
  const have = await listSnapshots(store);
  // SECURITY: bounded disk use, and an older snapshot is never dropped silently (CWE-400).
  if (have.length >= MAX_SNAPSHOTS) {
    throw new ToolError("resource_exhausted", `this workspace already has ${MAX_SNAPSHOTS} snapshots; drop one with workspace_snapshot_drop first`);
  }
  const tree = await scan(ctx.root, ctx);
  if (tree.files.length > ctx.limits.maxEntries) {
    throw new ToolError("resource_exhausted", "the workspace has more files than this node snapshots");
  }
  const id = randomBytes(8).toString("hex");
  const tmp = join(store, `.new-${id}`);
  const files = [];
  let bytes = 0;
  try {
    await mkdir(tmp, { mode: 0o700 });
    await mkdir(join(tmp, "files"), { mode: 0o700 });
    for (const d of tree.dirs) {
      await mkdir(join(tmp, "files", ...d.path.split("/")), { mode: 0o700 });
    }
    for (const f of tree.files) {
      checkAbort(ctx);
      const fh = await openSame(f.abs, f.st);
      let copy;
      try {
        copy = await copyHashed(fh, join(tmp, "files", ...f.path.split("/")), false);
      } finally {
        await fh.close();
      }
      bytes += copy.size;
      if (bytes > ctx.limits.maxWorkspaceBytes) {
        throw new ToolError("resource_exhausted", "the workspace is larger than this node snapshots");
      }
      files.push({ path: f.path, size: copy.size, sha256: copy.sha256 });
    }
    files.sort(byPath);
    const digest = manifestDigest(files);
    // Control characters in a label would only confuse a listing.
    const label = (args.label ?? "").replace(/[\u0000-\u001f\u007f]/g, " ");
    await writeNew(join(tmp, "manifest.json"), JSON.stringify({ v: 1, files: files.map((f) => [f.path, f.size, f.sha256]), dirs: tree.dirs.map((d) => d.path) }));
    await writeNew(join(tmp, "info.json"), JSON.stringify({ v: 1, snapshot_id: id, created_at: Math.floor(Date.now() / 1000), label, files: files.length, bytes, manifest_sha256: digest }));
    checkAbort(ctx);
    // The snapshot becomes visible in one step.
    await rename(tmp, join(store, id));
    return { snapshot_id: id, manifest_sha256: digest, files: files.length, bytes, skipped: tree.other.length, kept: have.length + 1, max: MAX_SNAPSHOTS };
  } catch (e) {
    await rm(tmp, { recursive: true, force: true }).catch(() => {});
    throw mapFsError(e);
  }
}

/**
 * loadManifest reads and checks a snapshot's manifest.
 * @returns {Promise<{files: Array<{path: string, size: number, sha256: string}>, dirs: string[]}>}
 * @throws {ToolError} failed_precondition (damaged) on anything unexpected
 *
 * SECURITY: every stored path passes checkRel again, so a tampered manifest cannot name a
 * path outside the workspace (CWE-22); counts are bounded (CWE-400).
 */
async function loadManifest(dir, ctx) {
  const text = await readSmall(join(dir, "manifest.json"), MAX_MANIFEST_BYTES);
  if (text === null) throw damaged();
  let v;
  try {
    v = JSON.parse(text);
  } catch {
    throw damaged();
  }
  if (v === null || typeof v !== "object" || v.v !== 1 || !Array.isArray(v.files) || !Array.isArray(v.dirs)) throw damaged();
  if (v.files.length > ctx.limits.maxEntries || v.dirs.length > ctx.limits.maxEntries * 4) throw damaged();
  const files = [];
  const seen = new Set();
  try {
    for (const e of v.files) {
      if (!Array.isArray(e) || e.length !== 3) throw damaged();
      const [path, size, sha256] = e;
      checkRel(path);
      if (!isSafeCount(size) || typeof sha256 !== "string" || !SHA_RE.test(sha256) || seen.has(path)) throw damaged();
      seen.add(path);
      files.push({ path, size, sha256 });
    }
    for (const d of v.dirs) {
      checkRel(d);
      if (seen.has(d)) throw damaged();
    }
  } catch {
    throw damaged();
  }
  return { files, dirs: v.dirs };
}

/**
 * snapshotRestore handles workspace_restore: make the workspace equal to a snapshot. Files
 * that differ are replaced, files and folders created since are deleted, and so is anything a
 * snapshot does not hold (links, special files). Unchanged files are left alone.
 *
 * @param {{snapshot_id: string}} args checked arguments
 * @param {object} ctx call context
 * @returns {Promise<{snapshot_id: string, manifest_sha256: string, restored: number,
 *   removed: number, unchanged: number}>}
 * @throws {ToolError} not_found for an unknown id; failed_precondition for a damaged snapshot
 *   (the workspace is then unchanged)
 *
 * A cancelled or failed restore can leave the workspace between the two states; running it
 * again completes it.
 */
export async function snapshotRestore(args, ctx) {
  const store = await storeDir(ctx, false);
  const id = args.snapshot_id;
  // SECURITY: the id is the only caller-chosen value in a store path (CWE-22).
  if (store === null || typeof id !== "string" || !ID_RE.test(id)) throw new ToolError("not_found", "no such snapshot");
  const dir = join(store, id);
  const dst = await lstatOrNull(dir);
  if (dst === null || !dst.isDirectory()) throw new ToolError("not_found", "no such snapshot");
  const info = await readInfo(dir, id);
  if (info === null) throw damaged();
  const man = await loadManifest(dir, ctx);
  if (manifestDigest([...man.files].sort(byPath)) !== info.manifest_sha256) throw damaged();
  // SECURITY: verify every stored file before the workspace is touched (NIST SI-7).
  const stored = (f) => join(dir, "files", ...f.path.split("/"));
  for (const f of man.files) {
    checkAbort(ctx);
    const st = await lstatOrNull(stored(f));
    if (st === null || !st.isFile() || st.size !== f.size) throw damaged();
    let fh;
    try {
      fh = await openSame(stored(f), st);
    } catch {
      throw damaged();
    }
    try {
      if ((await hashFile(fh)) !== f.sha256) throw damaged();
    } finally {
      await fh.close();
    }
  }
  const tree = await scan(ctx.root, ctx);
  const want = new Map(man.files.map((f) => [f.path, f]));
  const wantDirs = new Set(man.dirs);
  for (const f of man.files) {
    const segs = f.path.split("/");
    for (let i = 1; i < segs.length; i++) wantDirs.add(segs.slice(0, i).join("/"));
  }
  let restored = 0;
  let removed = 0;
  let unchanged = 0;
  try {
    // 1. Entries a snapshot never holds, and files that were not there. fs.rm removes a link
    //    itself and never follows it.
    for (const o of tree.other) {
      checkAbort(ctx);
      await rm(o.abs, { recursive: true, force: true });
      removed++;
    }
    const todo = new Map(want);
    for (const f of tree.files) {
      checkAbort(ctx);
      const w = want.get(f.path);
      if (w === undefined) {
        await unlink(f.abs);
        removed++;
        continue;
      }
      if (f.st.size !== w.size) continue;
      const fh = await openSame(f.abs, f.st);
      let same;
      try {
        same = (await hashFile(fh)) === w.sha256;
      } finally {
        await fh.close();
      }
      if (same) {
        unchanged++;
        todo.delete(f.path);
      }
    }
    // 2. Folders that were not there, children before parents.
    for (let i = tree.dirs.length - 1; i >= 0; i--) {
      const d = tree.dirs[i];
      if (wantDirs.has(d.path)) continue;
      checkAbort(ctx);
      try {
        await rmdir(d.abs);
      } catch (e) {
        if (!e || e.code !== "ENOTEMPTY") throw e;
        await rm(d.abs, { recursive: true, force: true });
      }
      removed++;
    }
    // 3. Folders of the snapshot, parents first ("a" sorts before "a/b").
    for (const d of [...wantDirs].sort()) {
      const abs = join(ctx.root, ...d.split("/"));
      const st = await lstatOrNull(abs);
      if (st !== null && st.isDirectory()) continue;
      if (st !== null) await rm(abs, { recursive: true, force: true });
      await mkdir(abs, { mode: 0o700 });
    }
    // 4. Files that are missing or differ: temporary file, flush, rename.
    for (const f of todo.values()) {
      checkAbort(ctx);
      const segs = f.path.split("/");
      const abs = join(ctx.root, ...segs);
      const cur = await lstatOrNull(abs);
      if (cur !== null && !cur.isFile()) await rm(abs, { recursive: true, force: true });
      const tmp = join(ctx.root, ...segs.slice(0, -1), `${TEMP_PREFIX}${randomBytes(8).toString("hex")}`);
      const st = await lstatOrNull(stored(f));
      if (st === null) throw damaged();
      const fh = await openSame(stored(f), st);
      try {
        const copy = await copyHashed(fh, tmp, true);
        // The store was verified above; this catches a change during the restore itself.
        if (copy.sha256 !== f.sha256) throw damaged();
        await rename(tmp, abs);
      } catch (e) {
        await unlink(tmp).catch(() => {});
        throw e;
      } finally {
        await fh.close();
      }
      restored++;
    }
  } catch (e) {
    throw mapFsError(e);
  }
  return { snapshot_id: id, manifest_sha256: info.manifest_sha256, restored, removed, unchanged };
}

/**
 * snapshotList handles workspace_snapshots.
 * @returns {Promise<{snapshots: object[], max: number}>} oldest first
 */
export async function snapshotList(_args, ctx) {
  const store = await storeDir(ctx, false);
  return { snapshots: store === null ? [] : await listSnapshots(store), max: MAX_SNAPSHOTS };
}

/**
 * snapshotDrop handles workspace_snapshot_drop: delete one snapshot (snapshot_id) or all of
 * them (all: true). The workspace itself is not changed.
 *
 * @param {{snapshot_id?: string, all?: boolean}} args checked arguments; exactly one is given
 * @returns {Promise<{dropped: string[], kept: number}>}
 * @throws {ToolError} invalid_argument unless exactly one is given; not_found for an unknown id
 */
export async function snapshotDrop(args, ctx) {
  if ((args.snapshot_id !== undefined) === (args.all === true)) {
    throw new ToolError("invalid_argument", "give exactly one of snapshot_id and all: true");
  }
  const store = await storeDir(ctx, false);
  const have = store === null ? [] : await listSnapshots(store);
  let ids;
  if (args.all === true) {
    ids = have.map((s) => s.snapshot_id);
  } else {
    // SECURITY: only an id that is listed (and so matches the fixed pattern) reaches a path.
    if (!have.some((s) => s.snapshot_id === args.snapshot_id)) throw new ToolError("not_found", "no such snapshot");
    ids = [args.snapshot_id];
  }
  const dropped = [];
  try {
    for (const id of ids) {
      checkAbort(ctx);
      await rm(join(store, id), { recursive: true, force: true });
      dropped.push(id);
    }
    if (store !== null) {
      await cleanPartial(store);
      // The store folder goes with its last snapshot; a non-empty one stays.
      if (dropped.length === have.length) await rmdir(store).catch(() => {});
    }
  } catch (e) {
    throw mapFsError(e);
  }
  return { dropped, kept: have.length - dropped.length };
}

/** workspace_diff limits: most files listed per call, and the largest file whose lines are compared. */
export const DIFF_MAX_FILES = 200;
export const DIFF_DEFAULT_FILES = 50;
const DIFF_MAX_FILE_BYTES = 256 * 1024;
/** Largest diff text per file and per call (characters); agent runs take at most 48 KiB per tool result. */
const DIFF_MAX_FILE_CHARS = 8 * 1024;
const DIFF_MAX_TOTAL_CHARS = 24 * 1024;
const utf8 = new TextDecoder("utf-8", { fatal: true });

/**
 * readText reads a regular file of at most DIFF_MAX_FILE_BYTES that is UTF-8 text without NUL bytes.
 * @returns {Promise<{text: string | null, sha256: string, why?: string}>} text is null for a binary or large file
 *   (why says which); sha256 is always the digest of the bytes read
 *
 * SECURITY: opened without following a link and compared with what lstat saw (CWE-59, CWE-367); the size is
 * bounded before the file is read (CWE-400).
 */
async function readText(abs, st) {
  const fh = await openSame(abs, st);
  try {
    if (st.size > DIFF_MAX_FILE_BYTES) return { text: null, sha256: await hashFile(fh), why: "too_large" };
    const buf = await fh.readFile();
    const sha256 = createHash("sha256").update(buf).digest("hex");
    if (buf.includes(0)) return { text: null, sha256, why: "binary" };
    try {
      return { text: utf8.decode(buf), sha256 };
    } catch {
      return { text: null, sha256, why: "binary" };
    }
  } finally {
    await fh.close();
  }
}

/**
 * snapshotDiff handles workspace_diff: what changed in the workspace since a snapshot, as a list of added, modified
 * and deleted files with a unified diff for each text file (diff.mjs). Nothing is changed.
 *
 * @param {{snapshot_id?: string, path?: string, max_files?: number, diff?: boolean}} args checked arguments;
 *   snapshot_id defaults to the newest snapshot, path ("" or a folder or file) limits the comparison
 * @param {object} ctx call context (root, store, limits, signal)
 * @returns {Promise<object>} {snapshot_id, label, created_at, path, added, modified, deleted, unchanged, files,
 *   truncated, diff_chars}; files: [{path, change, size_before?, size_after?, lines_added?, lines_removed?, diff?,
 *   diff_omitted?, diff_truncated?}]
 * @throws {ToolError} not_found when there is no such snapshot (or none at all); failed_precondition for a damaged
 *   snapshot; invalid_argument for a bad path
 *
 * SECURITY: read only (it never writes the workspace or the store). The id must be a listed snapshot, so only the
 * fixed pattern reaches a store path (CWE-22); the manifest digest is checked and every stored file used for a diff
 * is hashed against its manifest entry (NIST SI-7); lists, file sizes, diff text and diff work are bounded (CWE-400,
 * CWE-770); results hold workspace-relative paths and fixed codes only (CWE-209).
 */
export async function snapshotDiff(args, ctx) {
  const prefix = checkRel(args.path ?? "", { allowRoot: true }).join("/");
  const maxFiles = args.max_files ?? DIFF_DEFAULT_FILES;
  const wantDiff = args.diff !== false;
  const store = await storeDir(ctx, false);
  const have = (store === null ? [] : await listSnapshots(store)).filter((s) => !s.damaged);
  let info;
  if (args.snapshot_id === undefined) {
    info = have[have.length - 1];
    if (info === undefined) throw new ToolError("not_found", "there is no snapshot yet: save one with workspace_snapshot first");
  } else {
    // SECURITY: only an id that is listed (and so matches the fixed pattern) reaches a path (CWE-22).
    info = have.find((s) => s.snapshot_id === args.snapshot_id);
    if (info === undefined) throw new ToolError("not_found", "no such snapshot");
  }
  const dir = join(store, info.snapshot_id);
  const man = await loadManifest(dir, ctx);
  if (manifestDigest([...man.files].sort(byPath)) !== info.manifest_sha256) throw damaged();
  const inScope = (p) => prefix === "" || p === prefix || p.startsWith(prefix + "/");
  const before = new Map(man.files.filter((f) => inScope(f.path)).map((f) => [f.path, f]));
  const tree = await scan(ctx.root, ctx);
  const changes = [];
  let unchanged = 0;
  const now = new Map();
  for (const f of tree.files) {
    if (inScope(f.path)) now.set(f.path, f);
  }
  for (const [p, f] of now) {
    checkAbort(ctx);
    const w = before.get(p);
    if (w === undefined) {
      changes.push({ path: p, change: "added", cur: f });
      continue;
    }
    if (f.st.size === w.size) {
      const fh = await openSame(f.abs, f.st);
      let same;
      try {
        same = (await hashFile(fh)) === w.sha256;
      } finally {
        await fh.close();
      }
      if (same) {
        unchanged++;
        continue;
      }
    }
    changes.push({ path: p, change: "modified", cur: f, old: w });
  }
  for (const [p, w] of before) {
    if (!now.has(p)) changes.push({ path: p, change: "deleted", old: w });
  }
  changes.sort(byPath);
  const counts = { added: 0, modified: 0, deleted: 0 };
  for (const c of changes) counts[c.change]++;
  const budget = { steps: 0, max: DEFAULT_STEP_BUDGET };
  let total = 0;
  const files = [];
  try {
    for (const c of changes.slice(0, maxFiles)) {
      checkAbort(ctx);
      const e = { path: c.path, change: c.change };
      if (c.old) e.size_before = c.old.size;
      if (c.cur) e.size_after = c.cur.st.size;
      files.push(e);
      if (c.change === "deleted") continue;
      if (!wantDiff) {
        e.diff_omitted = "not_requested";
        continue;
      }
      if (total >= DIFF_MAX_TOTAL_CHARS) {
        e.diff_omitted = "output_limit";
        continue;
      }
      const cur = await readText(c.cur.abs, c.cur.st);
      let oldText = "";
      if (c.old) {
        const abs = join(dir, "files", ...c.old.path.split("/"));
        const st = await lstatOrNull(abs);
        if (st === null || !st.isFile() || st.size !== c.old.size) throw damaged();
        const got = await readText(abs, st);
        // SECURITY: a stored file is used only when it is the one the manifest names (NIST SI-7).
        if (got.sha256 !== c.old.sha256) throw damaged();
        if (got.text === null) {
          e.diff_omitted = got.why;
          continue;
        }
        oldText = got.text;
      }
      if (cur.text === null) {
        e.diff_omitted = cur.why;
        continue;
      }
      const h = unifiedHunks(oldText, cur.text, budget);
      e.lines_added = h.added;
      e.lines_removed = h.removed;
      const head = `--- ${c.old ? "a/" + c.path : "/dev/null"}\n+++ b/${c.path}\n`;
      let text = head + h.text;
      const room = Math.min(DIFF_MAX_FILE_CHARS, DIFF_MAX_TOTAL_CHARS - total);
      if (text.length > room) {
        // Cut at a line break, so every line shown is whole; the diff is then not complete.
        const cut = text.lastIndexOf("\n", room);
        text = cut > head.length ? text.slice(0, cut + 1) : head;
        e.diff_truncated = true;
      }
      total += text.length;
      e.diff = text;
    }
  } catch (err) {
    throw mapFsError(err);
  }
  return {
    snapshot_id: info.snapshot_id, label: info.label, created_at: info.created_at, path: prefix,
    ...counts, unchanged, files, truncated: changes.length > files.length, diff_chars: total,
  };
}
