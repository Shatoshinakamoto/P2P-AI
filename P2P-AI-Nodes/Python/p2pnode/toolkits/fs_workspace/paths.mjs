// paths.mjs - path checks and link-free resolution for the fs-workspace toolkit.
//
// Purpose: every tool of the toolkit receives workspace-relative paths written by a model or
// a user. This module turns such a path into a location inside one workspace folder, or
// refuses it. It is the toolkit's half of the path checks; the Go node checks the same
// arguments before it forwards a call (defense in depth).
//
// Inputs / trust boundaries: `rel` strings are untrusted. `root` is the workspace folder the
// Go supervisor named in the request metadata (never a tool argument), already checked by
// server.mjs to be a real directory directly under the workspace root.
//
// SECURITY controls:
//   - Canonical form only: no absolute paths, no `.`/`..`/empty segments, no backslashes,
//     no drive or stream separators (`:`), no NUL or control characters, no characters
//     Windows refuses, no trailing dot or space, no Windows device names, segment length
//     at most 255 bytes, whole path at most 4096 bytes (CWE-22, CWE-41, CWE-67, CWE-158).
//     The same rules as validSyncPath in the Go node, so anything a tool creates can be
//     sent back by workspace_delta.
//   - Links are never followed: every existing component is checked with lstat and must be
//     a real directory; the final entry is reported as it is (CWE-59).
//   - Names are exact on every file system: on case-insensitive ones (NTFS on Windows, APFS
//     on macOS by default) lstat also finds another spelling, so a component counts as present
//     only when its folder lists exactly that name; names that differ only in letter case or
//     Unicode normalization are refused as clashes (CWE-178, CWE-176).
//   - Files are opened with O_NOFOLLOW where the OS has it, and the opened file must be the
//     same file (device and inode) that lstat saw (CWE-367).
//   - The temporary-file prefix used by atomic writes is reserved and cannot be addressed.
//   - Errors carry fixed codes and messages, never host paths or OS messages (CWE-209).
//
// Dependencies: Node.js built-ins only (node:fs/promises, node:path, node:fs).

import { constants as fsc } from "node:fs";
import { lstat, open, readdir } from "node:fs/promises";
import { join } from "node:path";

/** Prefix of the temporary files written by atomic writes; tool paths may not use it. */
export const TEMP_PREFIX = ".p2p-tmp-";

/** Longest accepted path (bytes) and path segment (bytes). */
export const MAX_PATH_BYTES = 4096;
export const MAX_NAME_BYTES = 255;

// SECURITY: names Windows maps to devices whatever the extension (CWE-67). Mirrors the
// windowsDevices table of the Go node.
const WINDOWS_DEVICES = (() => {
  const s = new Set(["con", "prn", "aux", "nul"]);
  for (const p of ["com", "lpt"]) {
    for (const d of ["0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"]) {
      s.add(p + d);
    }
  }
  return s;
})();

/**
 * A tool failure with a fixed, client-safe code and message.
 * @property {string} code one of invalid_argument, not_found, already_exists,
 *   failed_precondition, resource_exhausted, permission_denied, cancelled, internal
 */
export class ToolError extends Error {
  /**
   * @param {string} code fixed error code
   * @param {string} message fixed, client-safe message (never a host path or OS text)
   */
  constructor(code, message) {
    super(message);
    this.code = code;
  }
}

/**
 * checkRel validates a workspace-relative path and returns its segments.
 *
 * @param {unknown} rel the untrusted path ("" names the workspace folder itself)
 * @param {{allowRoot?: boolean}} [opts] allowRoot: accept "" (the workspace folder)
 * @returns {string[]} the path's segments ([] for the workspace folder)
 * @throws {ToolError} invalid_argument when the path is not canonical or not portable
 *
 * SECURITY: refuses anything that could leave the workspace or mean something else on
 * another OS (CWE-22, CWE-41, CWE-67, CWE-158).
 */
export function checkRel(rel, opts = {}) {
  if (typeof rel !== "string") {
    throw new ToolError("invalid_argument", "path must be a string");
  }
  if (rel === "") {
    if (opts.allowRoot) return [];
    throw new ToolError("invalid_argument", "path must name an entry inside the workspace");
  }
  if (Buffer.byteLength(rel, "utf8") > MAX_PATH_BYTES) {
    throw new ToolError("invalid_argument", "path is too long");
  }
  // SECURITY: one canonical spelling only; the Go node refuses the same inputs.
  if (rel.includes("\\") || rel.includes(":") || rel.includes("\0") || rel.startsWith("/")) {
    throw new ToolError("invalid_argument", "path must be relative, with / separators");
  }
  const segs = rel.split("/");
  for (const seg of segs) {
    checkName(seg);
  }
  return segs;
}

/**
 * checkName validates one path segment (a file or folder name).
 * @param {string} seg the segment
 * @throws {ToolError} invalid_argument
 */
export function checkName(seg) {
  if (seg === "" || seg === "." || seg === "..") {
    throw new ToolError("invalid_argument", "path has an empty, . or .. segment");
  }
  if (Buffer.byteLength(seg, "utf8") > MAX_NAME_BYTES) {
    throw new ToolError("invalid_argument", "a name in the path is too long");
  }
  if (seg.endsWith(".") || seg.endsWith(" ")) {
    throw new ToolError("invalid_argument", "a name ends with a dot or a space");
  }
  for (const ch of seg) {
    const c = ch.codePointAt(0);
    // SECURITY: control characters, and the characters Windows refuses in names.
    if (c < 0x20 || c === 0x7f || '<>"|?*'.includes(ch)) {
      throw new ToolError("invalid_argument", "a name has a character that is not allowed");
    }
  }
  const dot = seg.indexOf(".");
  const base = (dot >= 0 ? seg.slice(0, dot) : seg).replace(/ +$/, "").toLowerCase();
  if (WINDOWS_DEVICES.has(base)) {
    throw new ToolError("invalid_argument", "a name is reserved on Windows");
  }
  if (seg.startsWith(TEMP_PREFIX)) {
    throw new ToolError("invalid_argument", "a name uses a reserved prefix");
  }
}

/**
 * locate walks segs below root without following links.
 *
 * Every component but the last must exist and be a real directory (lstat, so a link to a
 * directory is refused). The last component is looked up with lstat and reported as it is.
 * A component exists only when its folder lists exactly that name (hasExactName): on a
 * case-insensitive file system "readme.md" is missing when only "README.md" is there, as it
 * is on Linux.
 *
 * @param {string} root absolute path of the workspace folder
 * @param {string[]} segs segments from checkRel
 * @returns {Promise<{abs: string, parent: string, name: string, stat: import("node:fs").Stats | null}>}
 *   abs: the entry's absolute path (never returned to clients); stat: null when it does not exist
 * @throws {ToolError} not_found when a parent folder is missing, failed_precondition when a
 *   component is a link or a file
 *
 * SECURITY: CWE-59 (no link is ever traversed); CWE-178 (exact names, so a write to "readme.md"
 * can never replace "README.md" on Windows or macOS).
 */
export async function locate(root, segs) {
  let cur = root;
  for (let i = 0; i < segs.length - 1; i++) {
    const parent = cur;
    cur = join(cur, segs[i]);
    const st = await lstatOrNull(cur);
    if (st === null || !(await hasExactName(parent, segs[i]))) {
      throw new ToolError("not_found", "a folder in the path does not exist");
    }
    if (!st.isDirectory()) {
      // SECURITY: a symbolic link reports isDirectory() false under lstat.
      throw new ToolError("failed_precondition", "a component of the path is not a folder");
    }
  }
  if (segs.length === 0) {
    return { abs: root, parent: root, name: "", stat: await lstatOrNull(root) };
  }
  const name = segs[segs.length - 1];
  const abs = join(cur, name);
  let stat = await lstatOrNull(abs);
  // SECURITY: another spelling found by a case-insensitive lookup is not this entry (CWE-178);
  // the callers' caseClash check then refuses to create a clashing name.
  if (stat !== null && !(await hasExactName(cur, name))) stat = null;
  return { abs, parent: cur, name, stat };
}

/**
 * hasExactName reports whether a folder lists an entry spelled exactly `name`.
 *
 * @param {string} parent absolute folder path
 * @param {string} name one path segment
 * @returns {Promise<boolean>}
 * @throws {ToolError} mapped OS errors (fixed messages)
 */
export async function hasExactName(parent, name) {
  let names;
  try {
    names = await readdir(parent);
  } catch (e) {
    throw mapFsError(e);
  }
  return names.includes(name);
}

/**
 * lstatOrNull is lstat that returns null for a missing entry.
 * @param {string} p absolute path
 * @returns {Promise<import("node:fs").Stats | null>}
 */
export async function lstatOrNull(p) {
  try {
    return await lstat(p);
  } catch (e) {
    if (e && (e.code === "ENOENT" || e.code === "ENOTDIR")) return null;
    throw mapFsError(e);
  }
}

/**
 * openSame opens a regular file for reading and checks it is the file lstat reported.
 *
 * @param {string} abs absolute path from locate
 * @param {import("node:fs").Stats} seen the lstat result from locate
 * @returns {Promise<import("node:fs/promises").FileHandle>}
 * @throws {ToolError} failed_precondition when the entry is not a regular file or changed
 *
 * SECURITY: O_NOFOLLOW (where defined) refuses a link swapped in after the check, and the
 * device/inode comparison catches any other swap (CWE-59, CWE-367).
 */
export async function openSame(abs, seen) {
  if (!seen.isFile()) {
    throw new ToolError("failed_precondition", "the path is not a regular file");
  }
  const flags = fsc.O_RDONLY | (fsc.O_NOFOLLOW ?? 0);
  let fh;
  try {
    fh = await open(abs, flags);
  } catch (e) {
    throw mapFsError(e);
  }
  const st = await fh.stat();
  if (!st.isFile() || st.ino !== seen.ino || st.dev !== seen.dev) {
    await fh.close();
    throw new ToolError("failed_precondition", "the file changed while it was opened");
  }
  return fh;
}

/**
 * caseClash reports whether the folder holds another entry whose name differs from `name`
 * only in letter case or in Unicode normalization (`except` is ignored, for a rename that
 * only changes case).
 *
 * Such a pair could not be sent back to the gateway (workspace_delta refuses names that
 * collide when case is ignored) and would overwrite each other on Windows and macOS (APFS
 * also ignores normalization, CWE-176).
 *
 * @param {string} parent absolute folder path
 * @param {string} name the new name
 * @param {string} [except] a name to ignore
 * @returns {Promise<boolean>}
 */
export async function caseClash(parent, name, except) {
  const fold = (n) => n.normalize("NFC").toLowerCase();
  const lower = fold(name);
  let names;
  try {
    names = await readdir(parent);
  } catch (e) {
    throw mapFsError(e);
  }
  return names.some((n) => n !== name && n !== except && fold(n) === lower);
}

/**
 * mapFsError converts an OS error into a ToolError with a fixed message.
 * @param {any} e the error thrown by node:fs
 * @returns {ToolError}
 *
 * SECURITY: OS messages include absolute paths, so they are never passed on (CWE-209).
 */
export function mapFsError(e) {
  if (e instanceof ToolError) return e;
  switch (e && e.code) {
    case "ENOENT":
    case "ENOTDIR":
      return new ToolError("not_found", "no such file or folder");
    case "EEXIST":
      return new ToolError("already_exists", "the target already exists");
    case "ENOTEMPTY":
      return new ToolError("failed_precondition", "the folder is not empty");
    case "EISDIR":
      return new ToolError("failed_precondition", "the path is a folder");
    case "ELOOP":
      return new ToolError("failed_precondition", "the path is a link");
    case "EACCES":
    case "EPERM":
    case "ERR_ACCESS_DENIED":
      return new ToolError("permission_denied", "access denied");
    case "ENOSPC":
    case "EDQUOT":
      return new ToolError("resource_exhausted", "no space left");
    default:
      return new ToolError("internal", "file operation failed");
  }
}
