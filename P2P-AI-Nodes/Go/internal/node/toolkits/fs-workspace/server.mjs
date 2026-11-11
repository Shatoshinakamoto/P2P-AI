// server.mjs - MCP server (stdio transport) for the fs-workspace toolkit.
//
// Purpose: the process the Go node starts and supervises for workspace tools (MASTER-TODO
// section 4, slice F1; design record decision D10; guide docs/features/node-workspace-tools.md).
// It speaks the Model Context Protocol over stdin/stdout: newline-delimited JSON-RPC 2.0
// messages (initialize, ping, tools/list, tools/call, notifications/cancelled).
//
// Usage (by the Go supervisor only; see toolhost.go for the full command line):
//   node --permission --allow-fs-read=<toolkit dir> --allow-fs-read=<root> --allow-fs-write=<root>
//        --disallow-code-generation-from-strings --disable-proto=throw server.mjs
//        --root <workspace root> --max-file-bytes N --max-workspace-bytes N --max-entries N
//        --max-output-bytes N [--read-only]
//
// Inputs / trust boundaries: every message on stdin comes from the Go node, but tool
// arguments inside them were written by a model and are untrusted. The workspace a call may
// touch is named by the supervisor in params._meta["p2p-ai/workspace_id"], never by the
// arguments. Nothing is read from the environment.
//
// SECURITY controls:
//   - Runs under the Node.js permission model set by the supervisor: file reads limited to
//     this folder and the workspace root, writes to the workspace root, no child processes,
//     workers, native add-ons or WASI; code generation from strings disabled; __proto__
//     access throws (CWE-94, CWE-1321, least privilege).
//   - One workspace per call: the id is checked against the node's workspace id pattern and
//     the folder must be a real directory directly under the root (CWE-22, CWE-59).
//   - Bounded input: a message line longer than MAX_LINE_BYTES ends the process (the
//     supervisor restarts it); batches are refused (CWE-400).
//   - Bounded output: a response larger than --max-output-bytes is replaced by an error
//     (CWE-400). At most MAX_INFLIGHT calls run at once.
//   - Cancellation: notifications/cancelled stops a running call at its next check.
//   - Errors are fixed codes and messages; stderr gets only error codes, never arguments,
//     file contents or paths (CWE-209, CWE-532).
//
// Dependencies: Node.js 22.13 or later (stable permission model), built-ins only. No npm
// packages, so there is nothing to download or verify at run time; the Go node embeds these
// files and checks the tool manifest against a pinned SHA-256.

import { realpath } from "node:fs/promises";
import { basename, isAbsolute, join } from "node:path";
import { ToolError, lstatOrNull } from "./paths.mjs";
import { TOOLKIT, TOOLS, callTool } from "./tools.mjs";

/** Longest accepted input line (bytes). The Go node caps arguments well below this. */
const MAX_LINE_BYTES = 8 * 1024 * 1024;
/** Most calls running at once (the Go node has its own, lower cap). */
const MAX_INFLIGHT = 16;
/** Protocol versions this server speaks, newest first. */
const PROTOCOL_VERSIONS = ["2025-06-18", "2025-03-26", "2024-11-05"];
/** Workspace ids, as accepted by the Go node's WorkspaceManager. */
const WORKSPACE_ID_RE = /^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$/;
/** Request metadata key naming the workspace of a call. */
const META_WORKSPACE = "p2p-ai/workspace_id";

/**
 * parseArgs reads the command line set by the supervisor.
 * @param {string[]} argv process.argv.slice(2)
 * @returns {{root: string, readOnly: boolean, maxOutputBytes: number,
 *   limits: {maxFileBytes: number, maxWorkspaceBytes: number, maxEntries: number}}}
 * @throws {Error} on a missing or invalid option (the process then exits with code 2)
 */
function parseArgs(argv) {
  const opts = { readOnly: false };
  const num = (v, name) => {
    const n = Number(v);
    if (!Number.isSafeInteger(n) || n < 1) throw new Error(`invalid ${name}`);
    return n;
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    const next = () => {
      if (i + 1 >= argv.length) throw new Error(`missing value for ${a}`);
      return argv[++i];
    };
    switch (a) {
      case "--root": opts.root = next(); break;
      case "--max-file-bytes": opts.maxFileBytes = num(next(), a); break;
      case "--max-workspace-bytes": opts.maxWorkspaceBytes = num(next(), a); break;
      case "--max-entries": opts.maxEntries = num(next(), a); break;
      case "--max-output-bytes": opts.maxOutputBytes = num(next(), a); break;
      case "--read-only": opts.readOnly = true; break;
      default: throw new Error("unknown option");
    }
  }
  for (const k of ["root", "maxFileBytes", "maxWorkspaceBytes", "maxEntries", "maxOutputBytes"]) {
    if (opts[k] === undefined) throw new Error(`missing option ${k}`);
  }
  if (!isAbsolute(opts.root)) throw new Error("root must be absolute");
  return {
    root: opts.root,
    readOnly: opts.readOnly,
    maxOutputBytes: opts.maxOutputBytes,
    limits: { maxFileBytes: opts.maxFileBytes, maxWorkspaceBytes: opts.maxWorkspaceBytes, maxEntries: opts.maxEntries },
  };
}

let cfg;
try {
  cfg = parseArgs(process.argv.slice(2));
  // The root is used in its canonical form, so joins below it can be compared reliably.
  cfg.root = await realpath(cfg.root);
} catch {
  process.stderr.write("fs-workspace: invalid command line\n");
  process.exit(2);
}

let protocol = null; // negotiated version, set by initialize
const inflight = new Map(); // request id -> {aborted}

/** send writes one JSON-RPC message, replacing an oversized response by an error. */
function send(msg) {
  let line = JSON.stringify(msg);
  if (Buffer.byteLength(line, "utf8") > cfg.maxOutputBytes && msg.result && msg.id !== undefined) {
    line = JSON.stringify({ jsonrpc: "2.0", id: msg.id, result: toolError(new ToolError("resource_exhausted", "the result is larger than this node returns")) });
  }
  process.stdout.write(line + "\n");
}

/** rpcError sends a JSON-RPC error response. */
function rpcError(id, code, message) {
  send({ jsonrpc: "2.0", id: id ?? null, error: { code, message } });
}

/** toolError builds the CallToolResult for a failed tool call. */
function toolError(e) {
  const err = e instanceof ToolError ? e : new ToolError("internal", "the tool failed");
  const r = { content: [{ type: "text", text: `${err.code}: ${err.message}` }], isError: true };
  if (protocol === null || protocol >= "2025-06-18") r.structuredContent = { error: { code: err.code, message: err.message } };
  return r;
}

/**
 * workspaceRoot resolves and checks the workspace folder named by the supervisor.
 * @returns {Promise<string>} absolute path of the workspace folder
 * @throws {ToolError}
 */
async function workspaceRoot(meta) {
  const id = meta && typeof meta === "object" ? meta[META_WORKSPACE] : undefined;
  // SECURITY: ids starting with '.' are the Go node's private folders (CWE-22).
  if (typeof id !== "string" || !WORKSPACE_ID_RE.test(id) || id.startsWith(".")) {
    throw new ToolError("invalid_argument", "no valid workspace for this call");
  }
  const abs = join(cfg.root, id);
  const st = await lstatOrNull(abs);
  if (st === null) throw new ToolError("not_found", "no such workspace on this node");
  // SECURITY: lstat, so a link standing in for a workspace is refused (CWE-59).
  if (!st.isDirectory()) throw new ToolError("failed_precondition", "the workspace is not a folder");
  return abs;
}

/** handleCall runs tools/call and sends its result. */
async function handleCall(id, params) {
  const sig = { aborted: false };
  inflight.set(id, sig);
  try {
    if (typeof params.name !== "string" || !TOOLS.some((t) => t.name === params.name)) {
      rpcError(id, -32602, "unknown tool");
      return;
    }
    const root = await workspaceRoot(params._meta);
    // The snapshot store of a workspace is a folder beside it that no workspace id can name
    // (ids never start with '.'), so no tool path reaches it (snapshots.mjs).
    const store = join(cfg.root, `.snap-${basename(root)}`);
    const out = await callTool(params.name, params.arguments, { root, store, limits: cfg.limits, readOnly: cfg.readOnly, signal: sig });
    const r = { content: [{ type: "text", text: JSON.stringify(out) }], isError: false };
    if (protocol >= "2025-06-18") r.structuredContent = out;
    send({ jsonrpc: "2.0", id, result: r });
  } catch (e) {
    if (!(e instanceof ToolError)) process.stderr.write(`fs-workspace: ${params.name} failed (${e && e.code ? String(e.code).slice(0, 40) : "error"})\n`);
    send({ jsonrpc: "2.0", id, result: toolError(e) });
  } finally {
    inflight.delete(id);
  }
}

/** handle dispatches one parsed message. */
function handle(msg) {
  if (Array.isArray(msg) || msg === null || typeof msg !== "object" || msg.jsonrpc !== "2.0") {
    rpcError(null, -32600, "invalid request");
    return;
  }
  const isRequest = msg.id !== undefined && msg.id !== null;
  if (isRequest && typeof msg.id !== "number" && typeof msg.id !== "string") {
    rpcError(null, -32600, "invalid request id");
    return;
  }
  const params = msg.params && typeof msg.params === "object" ? msg.params : {};
  if (typeof msg.method !== "string") {
    return; // a response to a request this server never sends: ignore
  }
  if (!isRequest) {
    if (msg.method === "notifications/cancelled") {
      const sig = inflight.get(params.requestId);
      if (sig) sig.aborted = true;
    }
    return; // notifications/initialized and others need no answer
  }
  switch (msg.method) {
    case "initialize": {
      const asked = typeof params.protocolVersion === "string" ? params.protocolVersion : "";
      protocol = PROTOCOL_VERSIONS.includes(asked) ? asked : PROTOCOL_VERSIONS[0];
      send({ jsonrpc: "2.0", id: msg.id, result: { protocolVersion: protocol, capabilities: { tools: { listChanged: false } }, serverInfo: TOOLKIT } });
      return;
    }
    case "ping":
      send({ jsonrpc: "2.0", id: msg.id, result: {} });
      return;
    case "tools/list":
      if (protocol === null) return rpcError(msg.id, -32600, "not initialized");
      send({ jsonrpc: "2.0", id: msg.id, result: { tools: TOOLS } });
      return;
    case "tools/call":
      if (protocol === null) return rpcError(msg.id, -32600, "not initialized");
      if (inflight.has(msg.id)) return rpcError(msg.id, -32600, "duplicate request id");
      if (inflight.size >= MAX_INFLIGHT) {
        send({ jsonrpc: "2.0", id: msg.id, result: toolError(new ToolError("resource_exhausted", "too many calls at once")) });
        return;
      }
      handleCall(msg.id, params);
      return;
    default:
      rpcError(msg.id, -32601, "method not found");
  }
}

// Read newline-delimited JSON from stdin with a bounded buffer.
let pending = [];
let pendingBytes = 0;
process.stdin.on("data", (chunk) => {
  let start = 0;
  for (;;) {
    const nl = chunk.indexOf(10, start);
    if (nl < 0) break;
    pending.push(chunk.subarray(start, nl));
    const line = Buffer.concat(pending).toString("utf8").replace(/\r$/, "");
    pending = [];
    pendingBytes = 0;
    start = nl + 1;
    if (line.trim() === "") continue;
    let msg;
    try {
      msg = JSON.parse(line);
    } catch {
      rpcError(null, -32700, "parse error");
      continue;
    }
    handle(msg);
  }
  if (start < chunk.length) {
    pending.push(chunk.subarray(start));
    pendingBytes += chunk.length - start;
    // SECURITY: an unbounded line would grow memory without limit (CWE-400).
    if (pendingBytes > MAX_LINE_BYTES) {
      rpcError(null, -32700, "message too large");
      process.stderr.write("fs-workspace: input line too long\n");
      process.exit(3);
    }
  }
});
// When the supervisor closes stdin, running calls finish and the process then exits by itself.
process.stdin.on("end", () => {
  process.exitCode = 0;
});
process.on("uncaughtException", (e) => {
  process.stderr.write(`fs-workspace: internal error (${e && e.code ? String(e.code).slice(0, 40) : "error"})\n`);
  process.exit(1);
});
