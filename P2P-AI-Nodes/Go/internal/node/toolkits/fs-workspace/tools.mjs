// tools.mjs - the fixed tool manifest and handlers of the fs-workspace toolkit (version 1.4.0).
//
// Purpose: file tools for coding agents, confined to one workspace folder on the node:
// list_files, stat_file, read_file, search_text, find_files, file_info, extract_text
// (read-only) and write_file, make_directory, move_path, delete_path (change the workspace).
// Version 1.1.0 (slice H2, docs/features/text-extraction-and-search.md) added find_files,
// file_info, extract_text and search_text's include_documents; their parsers are in
// extract.mjs, zip.mjs and glob.mjs. Version 1.3.0 added the snapshot tools
// (workspace_snapshot, workspace_restore, workspace_snapshots, workspace_snapshot_drop;
// handlers in snapshots.mjs, guide docs/features/workspace-snapshots.md). Version 1.4.0 added workspace_diff (read
// only: what changed since a snapshot, with a unified diff per text file; diff.mjs). The manifest is fixed: the Go node pins
// the SHA-256 of the tools/list answer and refuses to use a toolkit whose manifest differs
// (toolkits.go, fsWorkspaceManifestSHA256). Changing anything in TOOLS means a new toolkit
// version and a new pinned digest.
//
// Inputs / trust boundaries: tool arguments are untrusted (written by a model). The context
// (workspace folder, limits, read-only flag) comes from the Go supervisor.
//
// SECURITY controls:
//   - Arguments are checked against the advertised JSON schema (types, ranges, lengths,
//     enums, required, no unknown properties) before a handler runs (CWE-20).
//   - Paths go through paths.mjs (canonical, portable, never through a link) (CWE-22, CWE-59).
//   - Bounded work: read length, write size, list and search result counts, files scanned,
//     search time and recursive delete size are all capped (CWE-400, CWE-770).
//   - Disk: a write may not make a file larger than max_file_bytes or the workspace larger
//     than max_workspace_bytes, or add files beyond max_entries (CWE-400).
//   - Writes are atomic (temporary file in the same folder, created exclusively with mode
//     0600, flushed, then renamed), so a crash or a cancel never leaves a half-written file
//     (CWE-362, CWE-732).
//   - Search is literal text only and file patterns are matched without regular expressions,
//     so no ReDoS (CWE-1333).
//   - Document parsing (extract_text, file_info, document search) runs one call at a time, on
//     files of at most 16 MiB, so the toolkit's bounded heap cannot be exhausted by parallel
//     calls on large documents (CWE-400, CWE-770).
//   - Read-only mode refuses every tool that changes the workspace (least privilege).
//   - Results contain workspace-relative paths only, never host paths (CWE-209).
//
// Dependencies: Node.js built-ins only (node:crypto, node:fs/promises, node:path, node:zlib in
// zip.mjs).

import { createHash, randomBytes } from "node:crypto";
import { constants as fsc } from "node:fs";
import { mkdir, open, readdir, rename, rm, rmdir, unlink } from "node:fs/promises";
import { join } from "node:path";
import { DOCUMENT_FORMATS, EXTRACT_MAX_FILE_BYTES, detect, extOf, extensionFits, extractText } from "./extract.mjs";
import { MAX_PATTERN_CHARS, compileGlob } from "./glob.mjs";
import { ToolError, caseClash, checkRel, locate, lstatOrNull, mapFsError, openSame } from "./paths.mjs";
import {
  DIFF_DEFAULT_FILES, DIFF_MAX_FILES, MAX_LABEL_CHARS, MAX_SNAPSHOTS, snapshotCreate, snapshotDiff, snapshotDrop, snapshotList, snapshotRestore,
} from "./snapshots.mjs";

/** Toolkit identity, checked by the Go supervisor during initialize. */
export const TOOLKIT = { name: "p2p-fs-workspace", version: "1.4.0" };

/** Largest read and write per call (bytes). */
export const MAX_READ_BYTES = 256 * 1024;
export const MAX_WRITE_BYTES = 1024 * 1024;
/** Search limits: largest file searched, time budget, preview length. */
const SEARCH_MAX_FILE_BYTES = 1024 * 1024;
const SEARCH_BUDGET_MS = 5000;
const PREVIEW_CHARS = 200;
/** Deepest folder nesting walked by recursive tools. */
const MAX_DEPTH = 64;
/** Most characters extract_text returns per call. */
export const MAX_EXTRACT_RETURN = 256 * 1024;
/** Most documents search_text opens per call with include_documents. */
const MAX_SEARCH_DOCUMENTS = 50;
/** Bytes file_info looks at when a file is too large to read whole. */
const HEAD_BYTES = 8192;
/** Most parts extract_text lists for one page. */
const MAX_PAGE_PARTS = 100;

const pathProp = (desc) => ({ type: "string", maxLength: 4096, description: desc });
const ro = { readOnlyHint: true, destructiveHint: false, idempotentHint: true, openWorldHint: false };

/**
 * The fixed manifest. Order, names, descriptions and schemas are part of the pinned digest.
 * @type {Array<{name: string, title: string, description: string, inputSchema: object, annotations: object}>}
 */
export const TOOLS = [
  {
    name: "list_files",
    title: "List files",
    description: "List the files and folders of a workspace folder. Links are shown but never followed.",
    inputSchema: {
      type: "object",
      properties: {
        path: pathProp("Folder to list, relative to the workspace root; empty for the root."),
        recursive: { type: "boolean", description: "Also list sub-folders." },
        max_entries: { type: "integer", minimum: 1, maximum: 1000, description: "Most entries to return (default 200)." },
      },
      additionalProperties: false,
    },
    annotations: ro,
  },
  {
    name: "stat_file",
    title: "File details",
    description: "Show the type, size, modification time and SHA-256 of one file or folder.",
    inputSchema: {
      type: "object",
      properties: { path: pathProp("File or folder, relative to the workspace root.") },
      required: ["path"],
      additionalProperties: false,
    },
    annotations: ro,
  },
  {
    name: "read_file",
    title: "Read a file",
    description: "Read part of a file as UTF-8 text or base64. Use offset and length to page through large files.",
    inputSchema: {
      type: "object",
      properties: {
        path: pathProp("File, relative to the workspace root."),
        offset: { type: "integer", minimum: 0, description: "First byte to read (default 0)." },
        length: { type: "integer", minimum: 1, maximum: MAX_READ_BYTES, description: "Most bytes to read (default 65536)." },
        encoding: { type: "string", enum: ["utf8", "base64"], description: "utf8 (default) or base64 for binary files." },
      },
      required: ["path"],
      additionalProperties: false,
    },
    annotations: ro,
  },
  {
    name: "search_text",
    title: "Search text",
    description: "Find lines containing a literal text (no regular expressions) in the workspace's text files.",
    inputSchema: {
      type: "object",
      properties: {
        query: { type: "string", minLength: 1, maxLength: 256, description: "Text to find." },
        path: pathProp("Folder to search, relative to the workspace root; empty for the root."),
        case_sensitive: { type: "boolean", description: "Match letter case (default true)." },
        max_results: { type: "integer", minimum: 1, maximum: 200, description: "Most matching lines to return (default 50)." },
        include_documents: { type: "boolean", description: "Also search the text of Word, Excel, PowerPoint and OpenDocument files, at most 50 per call (default false)." },
      },
      required: ["query"],
      additionalProperties: false,
    },
    annotations: ro,
  },
  {
    name: "find_files",
    title: "Find files",
    description: "Find files whose path matches a pattern: * and ? match within a name, ** matches any folders. A pattern without / matches file names in any folder.",
    inputSchema: {
      type: "object",
      properties: {
        pattern: { type: "string", minLength: 1, maxLength: MAX_PATTERN_CHARS, description: "Pattern, for example *.md or src/**/*_test.go." },
        path: pathProp("Folder to search, relative to the workspace root; empty for the root."),
        case_sensitive: { type: "boolean", description: "Match letter case (default true)." },
        max_results: { type: "integer", minimum: 1, maximum: 1000, description: "Most files to return (default 200)." },
      },
      required: ["pattern"],
      additionalProperties: false,
    },
    annotations: ro,
  },
  {
    name: "file_info",
    title: "File type",
    description: "Tell what a file is from its content: format, media type, text encoding, size, SHA-256, and whether extract_text can read it.",
    inputSchema: {
      type: "object",
      properties: { path: pathProp("File, relative to the workspace root.") },
      required: ["path"],
      additionalProperties: false,
    },
    annotations: ro,
  },
  {
    name: "extract_text",
    title: "Extract text",
    description: "Return the readable text of a text, HTML, Word (docx), Excel (xlsx), PowerPoint (pptx), OpenDocument or simple (unencrypted, Flate-compressed text) PDF file, with the sheets or slides each page covers. Scanned PDFs, other formats and encrypted files fail with a clear code. Use offset to page.",
    inputSchema: {
      type: "object",
      properties: {
        path: pathProp("File, relative to the workspace root."),
        offset: { type: "integer", minimum: 0, description: "First character of the extracted text to return (default 0)." },
        max_chars: { type: "integer", minimum: 1, maximum: MAX_EXTRACT_RETURN, description: "Most characters to return (default 65536)." },
      },
      required: ["path"],
      additionalProperties: false,
    },
    annotations: ro,
  },
  {
    name: "write_file",
    title: "Write a file",
    description: "Create or replace a file atomically with UTF-8 text or base64 content.",
    inputSchema: {
      type: "object",
      properties: {
        path: pathProp("File, relative to the workspace root."),
        text: { type: "string", maxLength: MAX_WRITE_BYTES, description: "New content as UTF-8 text." },
        base64: { type: "string", maxLength: Math.ceil(MAX_WRITE_BYTES / 3) * 4, description: "New content as base64 (instead of text)." },
        create_parents: { type: "boolean", description: "Create missing folders (default false)." },
        expected_sha256: { type: "string", pattern: "^[0-9a-f]{64}$", description: "Only write if the current file has this SHA-256." },
        must_not_exist: { type: "boolean", description: "Only write if the file does not exist yet." },
      },
      required: ["path"],
      additionalProperties: false,
    },
    annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: "make_directory",
    title: "Create a folder",
    description: "Create a folder in the workspace.",
    inputSchema: {
      type: "object",
      properties: {
        path: pathProp("Folder, relative to the workspace root."),
        parents: { type: "boolean", description: "Also create missing parent folders; an existing folder is not an error (default false)." },
      },
      required: ["path"],
      additionalProperties: false,
    },
    annotations: { readOnlyHint: false, destructiveHint: false, idempotentHint: true, openWorldHint: false },
  },
  {
    name: "move_path",
    title: "Move or rename",
    description: "Move or rename a file or folder inside the workspace.",
    inputSchema: {
      type: "object",
      properties: {
        from: pathProp("Existing file or folder, relative to the workspace root."),
        to: pathProp("New path, relative to the workspace root; its folder must exist."),
        overwrite: { type: "boolean", description: "Replace an existing file at the new path (default false)." },
      },
      required: ["from", "to"],
      additionalProperties: false,
    },
    annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: false, openWorldHint: false },
  },
  {
    name: "delete_path",
    title: "Delete",
    description: "Delete a file, or a folder (non-empty folders need recursive).",
    inputSchema: {
      type: "object",
      properties: {
        path: pathProp("File or folder, relative to the workspace root."),
        recursive: { type: "boolean", description: "Delete a folder and everything in it (default false)." },
      },
      required: ["path"],
      additionalProperties: false,
    },
    annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: true, openWorldHint: false },
  },
  // fs-workspace 1.3.0: snapshots (snapshots.mjs). They are kept beside the workspace, never in it.
  {
    name: "workspace_snapshot",
    title: "Save a snapshot",
    description: `Save a snapshot of every file in the workspace, to return to later with workspace_restore. At most ${MAX_SNAPSHOTS} snapshots are kept; drop one with workspace_snapshot_drop to make room.`,
    inputSchema: {
      type: "object",
      properties: {
        label: { type: "string", maxLength: MAX_LABEL_CHARS, description: "Short note to recognise the snapshot, for example before-refactor." },
      },
      additionalProperties: false,
    },
    annotations: { readOnlyHint: false, destructiveHint: false, idempotentHint: false, openWorldHint: false },
  },
  {
    name: "workspace_restore",
    title: "Restore a snapshot",
    description: "Put the workspace back exactly as a snapshot saved it: changed files are restored and files created since are deleted.",
    inputSchema: {
      type: "object",
      properties: {
        snapshot_id: { type: "string", pattern: "^[0-9a-f]{16}$", description: "Id returned by workspace_snapshot." },
      },
      required: ["snapshot_id"],
      additionalProperties: false,
    },
    annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: "workspace_snapshots",
    title: "List snapshots",
    description: "List the snapshots of the workspace, oldest first.",
    inputSchema: { type: "object", properties: {}, additionalProperties: false },
    annotations: ro,
  },
  {
    name: "workspace_snapshot_drop",
    title: "Delete snapshots",
    description: "Delete one snapshot, or all of them, to free space. The workspace files are not changed.",
    inputSchema: {
      type: "object",
      properties: {
        snapshot_id: { type: "string", pattern: "^[0-9a-f]{16}$", description: "Snapshot to delete." },
        all: { type: "boolean", description: "Delete every snapshot of the workspace (instead of snapshot_id)." },
      },
      additionalProperties: false,
    },
    annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: true, openWorldHint: false },
  },
  // fs-workspace 1.4.0: what changed since a snapshot (snapshots.mjs, diff.mjs). Read only.
  {
    name: "workspace_diff",
    title: "Changes since a snapshot",
    description: "Show what changed in the workspace since a snapshot: added, modified and deleted files, with a unified diff of each text file. Without snapshot_id the newest snapshot is used. Changes nothing.",
    inputSchema: {
      type: "object",
      properties: {
        snapshot_id: { type: "string", pattern: "^[0-9a-f]{16}$", description: "Snapshot to compare with (default: the newest)." },
        path: { type: "string", maxLength: 4096, description: "Only this folder or file, relative to the workspace root; empty for the whole workspace." },
        max_files: { type: "integer", minimum: 1, maximum: DIFF_MAX_FILES, description: `Most changed files to list (default ${DIFF_DEFAULT_FILES}).` },
        diff: { type: "boolean", description: "Include the line changes of each text file (default true); false lists the files only." },
      },
      additionalProperties: false,
    },
    annotations: ro,
  },
];

const BY_NAME = new Map(TOOLS.map((t) => [t.name, t]));

/**
 * validateArgs checks args against the subset of JSON Schema used in TOOLS.
 *
 * @param {object} schema an inputSchema from TOOLS
 * @param {unknown} args the untrusted arguments
 * @returns {Record<string, any>} the arguments (unchanged) when valid
 * @throws {ToolError} invalid_argument naming the offending property (never its value)
 *
 * SECURITY: allow-list validation at the trust boundary (CWE-20, OWASP ASVS V5.1).
 */
export function validateArgs(schema, args) {
  if (args === undefined || args === null) args = {};
  if (typeof args !== "object" || Array.isArray(args)) {
    throw new ToolError("invalid_argument", "arguments must be an object");
  }
  for (const key of Object.keys(args)) {
    if (!Object.prototype.hasOwnProperty.call(schema.properties, key)) {
      throw new ToolError("invalid_argument", `unknown argument ${safeKey(key)}`);
    }
  }
  for (const key of schema.required ?? []) {
    if (!Object.prototype.hasOwnProperty.call(args, key)) {
      throw new ToolError("invalid_argument", `missing argument ${key}`);
    }
  }
  for (const [key, spec] of Object.entries(schema.properties)) {
    if (!Object.prototype.hasOwnProperty.call(args, key)) continue;
    const v = args[key];
    const bad = () => new ToolError("invalid_argument", `invalid argument ${key}`);
    switch (spec.type) {
      case "string":
        if (typeof v !== "string") throw bad();
        if (spec.maxLength !== undefined && v.length > spec.maxLength) throw bad();
        if (spec.minLength !== undefined && v.length < spec.minLength) throw bad();
        if (spec.enum && !spec.enum.includes(v)) throw bad();
        // The patterns in TOOLS are fixed, linear ones (^[0-9a-f]{64}$, ^[0-9a-f]{16}$).
        if (spec.pattern && !new RegExp(spec.pattern).test(v)) throw bad();
        break;
      case "integer":
        if (typeof v !== "number" || !Number.isSafeInteger(v)) throw bad();
        if (spec.minimum !== undefined && v < spec.minimum) throw bad();
        if (spec.maximum !== undefined && v > spec.maximum) throw bad();
        break;
      case "boolean":
        if (typeof v !== "boolean") throw bad();
        break;
      default:
        throw bad();
    }
  }
  return args;
}

/** safeKey shortens an untrusted property name for an error message (no control characters). */
function safeKey(k) {
  return String(k).replace(/[^A-Za-z0-9_.-]/g, "?").slice(0, 40);
}

/**
 * isWriteTool reports whether the named tool changes the workspace.
 * @param {string} name tool name
 * @returns {boolean}
 */
export function isWriteTool(name) {
  const t = BY_NAME.get(name);
  return !!t && !t.annotations.readOnlyHint;
}

/**
 * callTool runs one tool.
 *
 * @param {string} name tool name (must be in TOOLS)
 * @param {unknown} rawArgs untrusted arguments
 * @param {{root: string, limits: {maxFileBytes: number, maxWorkspaceBytes: number, maxEntries: number},
 *          readOnly: boolean, signal: {aborted: boolean}}} ctx call context from server.mjs
 * @returns {Promise<object>} the structured result
 * @throws {ToolError}
 */
export async function callTool(name, rawArgs, ctx) {
  const tool = BY_NAME.get(name);
  if (!tool) throw new ToolError("invalid_argument", "unknown tool");
  // SECURITY: least privilege; the Go node refuses these too when it runs read-only.
  if (ctx.readOnly && !tool.annotations.readOnlyHint) {
    throw new ToolError("permission_denied", "this node runs workspace tools read-only");
  }
  const args = validateArgs(tool.inputSchema, rawArgs);
  return HANDLERS[name](args, ctx);
}

/** checkAbort throws when the supervisor cancelled the call. */
function checkAbort(ctx) {
  if (ctx.signal.aborted) throw new ToolError("cancelled", "the call was cancelled");
}

/** typeOf maps lstat results to the four entry types the tools report. */
function typeOf(st) {
  if (st.isFile()) return "file";
  if (st.isDirectory()) return "dir";
  if (st.isSymbolicLink()) return "link";
  return "other";
}

/**
 * walkTree lists entries below a folder, depth-first in name order, without following links.
 * visit(relPath, stat, absPath, depth) may return false to stop. Folders deeper than
 * MAX_DEPTH are reported but not entered.
 */
async function walkTree(absDir, relDir, depth, visit, ctx) {
  checkAbort(ctx);
  let names;
  try {
    names = await readdir(absDir);
  } catch (e) {
    throw mapFsError(e);
  }
  names.sort();
  for (const n of names) {
    const abs = join(absDir, n);
    const rel = relDir ? `${relDir}/${n}` : n;
    const st = await lstatOrNull(abs);
    if (st === null) continue; // removed meanwhile
    if ((await visit(rel, st, abs, depth)) === false) return false;
    if (st.isDirectory() && depth < MAX_DEPTH) {
      if ((await walkTree(abs, rel, depth + 1, visit, ctx)) === false) return false;
    }
  }
  return true;
}

/** usage returns the workspace's file count and total file bytes, refusing oversized trees. */
async function usage(ctx) {
  let files = 0;
  let bytes = 0;
  let entries = 0;
  await walkTree(ctx.root, "", 0, (rel, st) => {
    entries++;
    // SECURITY: bounded walk; a tree this large is refused rather than measured (CWE-400).
    if (entries > ctx.limits.maxEntries * 4) {
      throw new ToolError("resource_exhausted", "the workspace has too many entries");
    }
    if (st.isFile()) {
      files++;
      bytes += st.size;
    }
    return true;
  }, ctx);
  return { files, bytes };
}

/** sha256File hashes an opened file, up to limit bytes. */
async function sha256File(fh, limit) {
  const h = createHash("sha256");
  const buf = Buffer.allocUnsafe(64 * 1024);
  let total = 0;
  for (;;) {
    const { bytesRead } = await fh.read(buf, 0, buf.length, null);
    if (bytesRead === 0) break;
    total += bytesRead;
    if (total > limit) throw new ToolError("resource_exhausted", "the file is larger than this node allows");
    h.update(buf.subarray(0, bytesRead));
  }
  return h.digest("hex");
}

/**
 * decodeUtf8 decodes bytes as strict UTF-8. A multi-byte character cut by the end of a
 * range is left out (at most 3 bytes), so paging never breaks a character.
 * @returns {{text: string, used: number} | null} null when the bytes are not UTF-8 text
 */
function decodeUtf8(buf, atEnd) {
  const dec = new TextDecoder("utf-8", { fatal: true });
  for (let cut = 0; cut <= (atEnd ? 0 : 3) && cut <= buf.length; cut++) {
    try {
      return { text: dec.decode(buf.subarray(0, buf.length - cut)), used: buf.length - cut };
    } catch {
      // try a shorter slice
    }
  }
  return null;
}

/** readAt reads up to n bytes from position pos of an open file. */
async function readAt(fh, pos, n) {
  const buf = Buffer.alloc(n);
  let got = 0;
  while (got < n) {
    const { bytesRead } = await fh.read(buf, got, n - got, pos + got);
    if (bytesRead === 0) break;
    got += bytesRead;
  }
  return buf.subarray(0, got);
}

let gate = Promise.resolve();
/**
 * exclusive runs fn after every earlier exclusive call has finished, so at most one document
 * is parsed at a time (each may hold its file, a decompressed part and its text in memory).
 *
 * SECURITY: bounds the toolkit's memory under parallel calls (CWE-400, CWE-770); a call
 * cancelled while it waits does no work (checkAbort first).
 */
function exclusive(fn) {
  const run = gate.then(fn);
  gate = run.catch(() => {});
  return run;
}

/**
 * loadDocument reads a whole file for extraction and detects its format.
 * @returns {Promise<{buf: Buffer, det: object}>}
 * @throws {ToolError} resource_exhausted when the file is larger than the extraction limit
 */
async function loadDocument(abs, st, rel, ctx) {
  checkAbort(ctx);
  const limit = Math.min(EXTRACT_MAX_FILE_BYTES, ctx.limits.maxFileBytes);
  const fh = await openSame(abs, st);
  let buf;
  try {
    const size = (await fh.stat()).size;
    // SECURITY: the size is checked before anything is read (CWE-400).
    if (size > limit) throw new ToolError("resource_exhausted", "the file is larger than this node extracts (16 MiB)");
    buf = await readAt(fh, 0, size);
  } finally {
    await fh.close();
  }
  return { buf, det: detect(buf, rel, buf) };
}

/**
 * pageParts returns the parts that have text in [start, end), or contain start: the part a
 * page begins in and every part that begins inside it, at most MAX_PAGE_PARTS.
 *
 * SECURITY: bounds the part list of one answer however many parts the document has (CWE-400).
 * @returns {{parts: Array<{label: string, offset: number}>, truncated: boolean}}
 */
function pageParts(parts, start, end) {
  const out = [];
  for (let i = 0; i < parts.length; i++) {
    const p = parts[i];
    const nextOffset = i + 1 < parts.length ? parts[i + 1].offset : Infinity;
    if (p.offset >= end) break;
    if (nextOffset <= start) continue; // ends before the page
    if (out.length >= MAX_PAGE_PARTS) return { parts: out, truncated: true };
    out.push(p);
  }
  return { parts: out, truncated: false };
}

/** partAt returns the label of the part that contains a character offset. */
function partAt(parts, offset) {
  let label;
  for (const p of parts) {
    if (p.offset > offset) break;
    label = p.label;
  }
  return label;
}

const HANDLERS = {
  /** list_files: entries of one folder, optionally recursive, sorted by path. */
  async list_files(args, ctx) {
    const segs = checkRel(args.path ?? "", { allowRoot: true });
    const max = args.max_entries ?? 200;
    const loc = await locate(ctx.root, segs);
    if (loc.stat === null) throw new ToolError("not_found", "no such folder");
    if (!loc.stat.isDirectory()) throw new ToolError("failed_precondition", "the path is not a folder");
    const base = segs.join("/");
    const entries = [];
    let truncated = false;
    const visit = (rel, st) => {
      if (entries.length >= max) {
        truncated = true;
        return false;
      }
      const e = { path: rel, type: typeOf(st) };
      if (st.isFile()) e.bytes = st.size;
      entries.push(e);
      return true;
    };
    if (args.recursive) {
      await walkTree(loc.abs, base, 0, visit, ctx);
    } else {
      let names;
      try {
        names = await readdir(loc.abs);
      } catch (e) {
        throw mapFsError(e);
      }
      names.sort();
      for (const n of names) {
        const st = await lstatOrNull(join(loc.abs, n));
        if (st !== null && visit(base ? `${base}/${n}` : n, st) === false) break;
      }
    }
    return { path: base, entries, truncated };
  },

  /** stat_file: type, size, mtime and, for files, SHA-256. */
  async stat_file(args, ctx) {
    const segs = checkRel(args.path, { allowRoot: true });
    const loc = await locate(ctx.root, segs);
    if (loc.stat === null) throw new ToolError("not_found", "no such file or folder");
    const out = { path: segs.join("/"), type: typeOf(loc.stat), modified: loc.stat.mtime.toISOString() };
    if (loc.stat.isFile()) {
      out.bytes = loc.stat.size;
      const fh = await openSame(loc.abs, loc.stat);
      try {
        out.sha256 = await sha256File(fh, ctx.limits.maxFileBytes);
      } finally {
        await fh.close();
      }
    }
    return out;
  },

  /** read_file: a byte range as UTF-8 text or base64. */
  async read_file(args, ctx) {
    const segs = checkRel(args.path);
    const loc = await locate(ctx.root, segs);
    if (loc.stat === null) throw new ToolError("not_found", "no such file");
    const offset = args.offset ?? 0;
    const length = args.length ?? 65536;
    const fh = await openSame(loc.abs, loc.stat);
    try {
      const size = (await fh.stat()).size;
      if (offset > size) throw new ToolError("invalid_argument", "offset is past the end of the file");
      const want = Math.min(length, size - offset);
      const buf = Buffer.alloc(want);
      let got = 0;
      while (got < want) {
        const { bytesRead } = await fh.read(buf, got, want - got, offset + got);
        if (bytesRead === 0) break;
        got += bytesRead;
      }
      const data = buf.subarray(0, got);
      const out = { path: segs.join("/"), offset, size };
      if ((args.encoding ?? "utf8") === "base64") {
        out.base64 = data.toString("base64");
        out.bytes_read = got;
      } else {
        const d = decodeUtf8(data, offset + got >= size);
        if (d === null) throw new ToolError("failed_precondition", "the file is not UTF-8 text; read it with encoding base64");
        out.text = d.text;
        out.bytes_read = d.used;
      }
      out.eof = offset + out.bytes_read >= size;
      return out;
    } finally {
      await fh.close();
    }
  },

  /** search_text: literal search through text files, bounded in results, files, size and time. */
  async search_text(args, ctx) {
    const segs = checkRel(args.path ?? "", { allowRoot: true });
    const loc = await locate(ctx.root, segs);
    if (loc.stat === null) throw new ToolError("not_found", "no such folder");
    if (!loc.stat.isDirectory()) throw new ToolError("failed_precondition", "the path is not a folder");
    const cs = args.case_sensitive ?? true;
    const needle = cs ? args.query : args.query.toLowerCase();
    const max = args.max_results ?? 50;
    const docs = args.include_documents ?? false;
    const deadline = Date.now() + SEARCH_BUDGET_MS;
    const hits = [];
    let scanned = 0;
    let docsScanned = 0;
    let docsSkipped = 0;
    let truncated = false;
    await walkTree(loc.abs, segs.join("/"), 0, async (rel, st, abs) => {
      checkAbort(ctx);
      if (Date.now() > deadline || scanned >= ctx.limits.maxEntries) {
        truncated = true;
        return false;
      }
      if (docs && st.isFile() && DOCUMENT_FORMATS.has(extOf(rel))) {
        // SECURITY: a bounded number of documents per call, each within the extraction limits.
        if (docsScanned >= MAX_SEARCH_DOCUMENTS || st.size > Math.min(EXTRACT_MAX_FILE_BYTES, ctx.limits.maxFileBytes)) {
          docsSkipped++;
          return true;
        }
        docsScanned++;
        let text;
        try {
          text = await exclusive(async () => {
            const { buf, det } = await loadDocument(abs, st, rel, ctx);
            return extractText(buf, det, ctx);
          });
        } catch (e) {
          if (e instanceof ToolError && e.code === "cancelled") throw e;
          docsSkipped++; // encrypted, damaged, not really a document, or changed meanwhile
          return true;
        }
        let start = 0;
        for (const line of text.text.split("\n")) {
          const col = (cs ? line : line.toLowerCase()).indexOf(needle);
          if (col >= 0) {
            if (hits.length >= max) {
              truncated = true;
              return false;
            }
            const hit = { path: rel, offset: start + col, preview: Array.from(line).slice(0, PREVIEW_CHARS).join("") };
            const part = partAt(text.parts, start + col);
            if (part !== undefined) hit.part = part;
            hits.push(hit);
          }
          start += line.length + 1;
        }
        return true;
      }
      if (!st.isFile() || st.size > SEARCH_MAX_FILE_BYTES) return true;
      scanned++;
      let fh;
      try {
        fh = await openSame(abs, st);
      } catch {
        return true; // changed or unreadable: skip it
      }
      let buf;
      try {
        buf = Buffer.alloc(st.size);
        let got = 0;
        while (got < st.size) {
          const { bytesRead } = await fh.read(buf, got, st.size - got, got);
          if (bytesRead === 0) break;
          got += bytesRead;
        }
        buf = buf.subarray(0, got);
      } finally {
        await fh.close();
      }
      // Binary files (a NUL in the first 8 KiB) are skipped, as git does.
      if (buf.subarray(0, 8192).includes(0)) return true;
      const text = decodeUtf8(buf, true);
      if (text === null) return true;
      const lines = text.text.split("\n");
      for (let i = 0; i < lines.length; i++) {
        const line = lines[i];
        const col = (cs ? line : line.toLowerCase()).indexOf(needle);
        if (col < 0) continue;
        if (hits.length >= max) {
          truncated = true;
          return false;
        }
        hits.push({ path: rel, line: i + 1, column: col + 1, preview: Array.from(line.replace(/\r$/, "")).slice(0, PREVIEW_CHARS).join("") });
      }
      return true;
    }, ctx);
    const out = { query: args.query, hits, files_scanned: scanned, truncated };
    if (docs) {
      out.documents_scanned = docsScanned;
      out.documents_skipped = docsSkipped;
    }
    return out;
  },

  /** find_files: files below a folder whose path matches a glob pattern (glob.mjs). */
  async find_files(args, ctx) {
    const segs = checkRel(args.path ?? "", { allowRoot: true });
    const match = compileGlob(args.pattern, args.case_sensitive ?? true);
    const loc = await locate(ctx.root, segs);
    if (loc.stat === null) throw new ToolError("not_found", "no such folder");
    if (!loc.stat.isDirectory()) throw new ToolError("failed_precondition", "the path is not a folder");
    const base = segs.join("/");
    const max = args.max_results ?? 200;
    const deadline = Date.now() + SEARCH_BUDGET_MS;
    const matches = [];
    let scanned = 0;
    let truncated = false;
    // Paths are matched relative to the searched folder and reported relative to the workspace.
    await walkTree(loc.abs, "", 0, (rel, st) => {
      // SECURITY: bounded walk in entries and time (CWE-400).
      if (Date.now() > deadline || scanned >= ctx.limits.maxEntries * 4) {
        truncated = true;
        return false;
      }
      scanned++;
      if (!st.isFile() || !match(rel)) return true;
      if (matches.length >= max) {
        truncated = true;
        return false;
      }
      matches.push({ path: base ? `${base}/${rel}` : rel, bytes: st.size });
      return true;
    }, ctx);
    return { pattern: args.pattern, path: base, matches, entries_scanned: scanned, truncated };
  },

  /** file_info: the format detected from the content, with size, hash and extractability. */
  async file_info(args, ctx) {
    const segs = checkRel(args.path);
    const rel = segs.join("/");
    const loc = await locate(ctx.root, segs);
    if (loc.stat === null) throw new ToolError("not_found", "no such file");
    if (!loc.stat.isFile()) throw new ToolError("failed_precondition", "the path is not a regular file");
    return exclusive(async () => {
      checkAbort(ctx);
      const fh = await openSame(loc.abs, loc.stat);
      try {
        const st = await fh.stat();
        const limit = Math.min(EXTRACT_MAX_FILE_BYTES, ctx.limits.maxFileBytes);
        const whole = st.size <= limit ? await readAt(fh, 0, st.size) : null;
        const head = whole ?? (await readAt(fh, 0, HEAD_BYTES));
        // Files over the node's file size limit are described without a hash (stat_file refuses them).
        const sha256 = whole !== null ? createHash("sha256").update(whole).digest("hex")
          : st.size <= ctx.limits.maxFileBytes ? await sha256File(fh, ctx.limits.maxFileBytes) : undefined;
        const det = detect(head, rel, whole);
        const out = { path: rel, bytes: st.size, modified: st.mtime.toISOString(), format: det.format,
          media_type: det.media_type, kind: det.kind, extractable: det.extractable && whole !== null,
          extension_matches: extensionFits(rel, det) };
        if (sha256 !== undefined) out.sha256 = sha256;
        if (det.encoding) out.encoding = det.encoding;
        if (det.encrypted) out.encrypted = true;
        if (det.entries !== undefined) out.entries = det.entries;
        if (whole === null) out.too_large_to_extract = true;
        if (whole !== null && (det.encoding === "utf-8" || det.encoding === "utf-8-bom")) {
          let lines = 0;
          for (let i = whole.indexOf(10); i >= 0; i = whole.indexOf(10, i + 1)) lines++;
          if (whole.length > 0 && whole[whole.length - 1] !== 10) lines++;
          out.lines = lines;
        }
        return out;
      } finally {
        await fh.close();
      }
    });
  },

  /** extract_text: a page of a file's extracted text, with part offsets for citations. */
  async extract_text(args, ctx) {
    const segs = checkRel(args.path);
    const rel = segs.join("/");
    const loc = await locate(ctx.root, segs);
    if (loc.stat === null) throw new ToolError("not_found", "no such file");
    if (!loc.stat.isFile()) throw new ToolError("failed_precondition", "the path is not a regular file");
    const offset = args.offset ?? 0;
    const max = args.max_chars ?? 65536;
    return exclusive(async () => {
      const { buf, det } = await loadDocument(loc.abs, loc.stat, rel, ctx);
      const r = extractText(buf, det, ctx);
      if (offset > r.text.length) throw new ToolError("invalid_argument", "offset is past the end of the text");
      let end = Math.min(r.text.length, offset + max);
      // Never cut a surrogate pair in half.
      const last = r.text.charCodeAt(end - 1);
      if (end < r.text.length && end > offset && last >= 0xd800 && last <= 0xdbff) end--;
      // Only the parts of this page (with absolute offsets), so the answer stays small for
      // workbooks with many sheets; parts_total tells how many the whole text has.
      const pp = pageParts(r.parts, offset, end);
      const out = {
        path: rel,
        // The hash of the bytes the text came from, for citations (no gap between hash and read).
        sha256: createHash("sha256").update(buf).digest("hex"),
        format: det.format,
        media_type: det.media_type,
        offset,
        text: r.text.slice(offset, end),
        chars: end - offset,
        total_chars: r.text.length,
        eof: end >= r.text.length,
        truncated: r.truncated,
        parts: pp.parts,
        parts_total: r.parts.length,
      };
      if (pp.truncated) out.parts_truncated = true;
      return out;
    });
  },

  /** write_file: atomic create or replace, with size, quota and optional version checks. */
  async write_file(args, ctx) {
    const segs = checkRel(args.path);
    if ((args.text === undefined) === (args.base64 === undefined)) {
      throw new ToolError("invalid_argument", "give exactly one of text and base64");
    }
    let data;
    if (args.text !== undefined) {
      data = Buffer.from(args.text, "utf8");
    } else {
      // SECURITY: strict base64 only; Buffer.from silently skips bad characters.
      if (!/^[A-Za-z0-9+/]*={0,2}$/.test(args.base64) || args.base64.length % 4 !== 0) {
        throw new ToolError("invalid_argument", "invalid base64");
      }
      data = Buffer.from(args.base64, "base64");
    }
    if (data.length > Math.min(MAX_WRITE_BYTES, ctx.limits.maxFileBytes)) {
      throw new ToolError("resource_exhausted", "the content is larger than this node allows");
    }
    if (args.create_parents && segs.length > 1) {
      await makeDirs(ctx.root, segs.slice(0, -1), ctx);
    }
    const loc = await locate(ctx.root, segs);
    const cur = loc.stat;
    if (cur !== null && !cur.isFile()) throw new ToolError("failed_precondition", "the path exists and is not a regular file");
    if (cur !== null && args.must_not_exist) throw new ToolError("already_exists", "the file already exists");
    if (args.expected_sha256 !== undefined) {
      if (cur === null) throw new ToolError("failed_precondition", "the file does not exist");
      const fh = await openSame(loc.abs, cur);
      let sum;
      try {
        sum = await sha256File(fh, ctx.limits.maxFileBytes);
      } finally {
        await fh.close();
      }
      if (sum !== args.expected_sha256) throw new ToolError("failed_precondition", "the file changed (SHA-256 differs)");
    }
    if (cur === null && (await caseClash(loc.parent, loc.name))) {
      throw new ToolError("already_exists", "a name differing only in letter case exists");
    }
    // SECURITY: disk limits for the whole workspace, counted before writing (CWE-400).
    const u = await usage(ctx);
    if (cur === null && u.files + 1 > ctx.limits.maxEntries) {
      throw new ToolError("resource_exhausted", "the workspace has the most files this node allows");
    }
    if (u.bytes - (cur ? cur.size : 0) + data.length > ctx.limits.maxWorkspaceBytes) {
      throw new ToolError("resource_exhausted", "the workspace would be larger than this node allows");
    }
    checkAbort(ctx);
    const tmp = join(loc.parent, `.p2p-tmp-${randomBytes(8).toString("hex")}`);
    // SECURITY: created exclusively (never an existing file or link), owner-only (CWE-59, CWE-732).
    const flags = fsc.O_WRONLY | fsc.O_CREAT | fsc.O_EXCL | (fsc.O_NOFOLLOW ?? 0);
    let fh;
    try {
      fh = await open(tmp, flags, 0o600);
    } catch (e) {
      throw mapFsError(e);
    }
    try {
      try {
        await fh.writeFile(data);
        await fh.datasync();
      } finally {
        await fh.close();
      }
      checkAbort(ctx);
      await rename(tmp, loc.abs);
    } catch (e) {
      await unlink(tmp).catch(() => {});
      throw mapFsError(e);
    }
    return { path: segs.join("/"), bytes: data.length, sha256: createHash("sha256").update(data).digest("hex"), created: cur === null };
  },

  /** make_directory: one folder, or a chain with parents. */
  async make_directory(args, ctx) {
    const segs = checkRel(args.path);
    if (args.parents) {
      const created = await makeDirs(ctx.root, segs, ctx);
      return { path: segs.join("/"), created };
    }
    const loc = await locate(ctx.root, segs);
    if (loc.stat !== null) throw new ToolError("already_exists", "the path already exists");
    if (await caseClash(loc.parent, loc.name)) throw new ToolError("already_exists", "a name differing only in letter case exists");
    try {
      await mkdir(loc.abs, { mode: 0o700 });
    } catch (e) {
      throw mapFsError(e);
    }
    return { path: segs.join("/"), created: true };
  },

  /** move_path: rename inside the workspace; never onto a folder, never into itself. */
  async move_path(args, ctx) {
    const from = checkRel(args.from);
    const to = checkRel(args.to);
    const fromRel = from.join("/");
    const toRel = to.join("/");
    if (toRel === fromRel) throw new ToolError("invalid_argument", "from and to are the same path");
    if (toRel.startsWith(`${fromRel}/`)) throw new ToolError("invalid_argument", "a folder cannot move into itself");
    const src = await locate(ctx.root, from);
    if (src.stat === null) throw new ToolError("not_found", "no such file or folder");
    if (!src.stat.isFile() && !src.stat.isDirectory()) throw new ToolError("failed_precondition", "only files and folders can be moved");
    const dst = await locate(ctx.root, to);
    const caseOnly = toRel.toLowerCase() === fromRel.toLowerCase();
    if (dst.stat !== null && !caseOnly) {
      if (!args.overwrite) throw new ToolError("already_exists", "the target already exists");
      if (!dst.stat.isFile() || !src.stat.isFile()) throw new ToolError("failed_precondition", "only a file can replace a file");
    }
    if (dst.stat === null && (await caseClash(dst.parent, dst.name, caseOnly ? src.name : undefined))) {
      throw new ToolError("already_exists", "a name differing only in letter case exists");
    }
    checkAbort(ctx);
    try {
      await rename(src.abs, dst.abs);
    } catch (e) {
      throw mapFsError(e);
    }
    return { from: fromRel, to: toRel, type: typeOf(src.stat) };
  },

  /** delete_path: a file or link, an empty folder, or (recursive) a bounded folder tree. */
  async delete_path(args, ctx) {
    const segs = checkRel(args.path);
    const loc = await locate(ctx.root, segs);
    if (loc.stat === null) throw new ToolError("not_found", "no such file or folder");
    let removed = 1;
    try {
      if (!loc.stat.isDirectory()) {
        // A file, or a link (the link itself is removed, never its target).
        await unlink(loc.abs);
      } else if (!args.recursive) {
        await rmdir(loc.abs);
      } else {
        // SECURITY: count first, so a huge tree is refused instead of half-deleted (CWE-400).
        let n = 0;
        await walkTree(loc.abs, "", 0, (rel, st, abs, depth) => {
          n++;
          if (n > ctx.limits.maxEntries) throw new ToolError("resource_exhausted", "the folder has more entries than this node deletes at once");
          // A folder the count cannot enter would be deleted uncounted.
          if (st.isDirectory() && depth >= MAX_DEPTH) throw new ToolError("resource_exhausted", "the folder is nested too deeply to delete at once");
          return true;
        }, ctx);
        checkAbort(ctx);
        // fs.rm removes links themselves and never follows them.
        await rm(loc.abs, { recursive: true, force: false });
        removed = n + 1;
      }
    } catch (e) {
      throw mapFsError(e);
    }
    return { path: segs.join("/"), type: typeOf(loc.stat), removed };
  },

  // Snapshots (snapshots.mjs): saved beside the workspace, verified before a restore.
  workspace_snapshot: snapshotCreate,
  workspace_restore: snapshotRestore,
  workspace_snapshots: snapshotList,
  workspace_snapshot_drop: snapshotDrop,
  workspace_diff: snapshotDiff,
};

/**
 * makeDirs creates every missing folder of segs below root; existing ones must be real folders.
 * @returns {Promise<boolean>} whether anything was created
 */
async function makeDirs(root, segs, ctx) {
  let created = false;
  for (let i = 1; i <= segs.length; i++) {
    checkAbort(ctx);
    const loc = await locate(root, segs.slice(0, i));
    if (loc.stat !== null) {
      if (!loc.stat.isDirectory()) throw new ToolError("failed_precondition", "a component of the path is not a folder");
      continue;
    }
    if (await caseClash(loc.parent, loc.name)) throw new ToolError("already_exists", "a name differing only in letter case exists");
    try {
      await mkdir(loc.abs, { mode: 0o700 });
    } catch (e) {
      throw mapFsError(e);
    }
    created = true;
  }
  return created;
}
