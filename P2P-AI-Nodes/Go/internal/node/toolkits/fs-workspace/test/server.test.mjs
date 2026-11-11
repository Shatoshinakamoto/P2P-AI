// Protocol tests for server.mjs (node --test): the server is started the way the Go
// supervisor starts it (permission model on), and driven over stdin/stdout.
//
// SECURITY: checks that the workspace comes only from request metadata, that a link
// standing in for a workspace is refused, that the permission model is active, and that an
// oversized message ends the process (CWE-22, CWE-59, CWE-400).

import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { mkdtemp, mkdir, readFile, readdir, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { after, before, test as nodeTest } from "node:test";
import { fileURLToPath } from "node:url";

const kit = join(dirname(fileURLToPath(import.meta.url)), "..");
let root;
// Every server a test starts, so a failed assertion cannot leave one running (which would
// keep the test process alive).
const children = new Set();

before(async () => {
  root = await mkdtemp(join(tmpdir(), "fsws-srv-"));
  await mkdir(join(root, "ws1"));
  await mkdir(join(root, ".hidden")); // a private folder of the node: never a workspace
  await writeFile(join(root, "ws1", "a.txt"), "alpha\n");
  await symlink(join(root, "ws1"), join(root, "ws-link"));
});
after(async () => {
  for (const p of children) p.kill("SIGKILL");
  await rm(root, { recursive: true, force: true });
});

/** start runs the server with the supervisor's flags and returns a small client. */
function start(extra = [], maxOut = "1048576") {
  const p = spawn(process.execPath, [
    "--permission", `--allow-fs-read=${kit}`, `--allow-fs-read=${root}`, `--allow-fs-write=${root}`,
    "--disallow-code-generation-from-strings", "--disable-proto=throw", join(kit, "server.mjs"),
    "--root", root, "--max-file-bytes", "1048576", "--max-workspace-bytes", "8388608", "--max-entries", "100",
    "--max-output-bytes", maxOut, ...extra,
  ], { stdio: ["pipe", "pipe", "pipe"], env: {} });
  children.add(p);
  p.on("exit", () => children.delete(p));
  let buf = "";
  const waiters = new Map();
  p.stdout.on("data", (d) => {
    buf += d;
    let nl;
    while ((nl = buf.indexOf("\n")) >= 0) {
      const msg = JSON.parse(buf.slice(0, nl));
      buf = buf.slice(nl + 1);
      const w = waiters.get(msg.id);
      if (w) w(msg);
    }
  });
  p.stdin.on("error", () => {}); // the server may exit while a test still writes
  const exited = new Promise((res) => p.on("exit", (code) => res(code)));
  let next = 1;
  return {
    send: (m) => p.stdin.write(JSON.stringify(m) + "\n"),
    req(method, params) {
      const id = next++;
      const done = new Promise((res) => waiters.set(id, res));
      p.stdin.write(JSON.stringify({ jsonrpc: "2.0", id, method, params }) + "\n");
      return done;
    },
    raw: (s) => p.stdin.write(s),
    nextNull: () => new Promise((res) => waiters.set(null, res)),
    end: () => p.stdin.end(),
    exited,
  };
}

const meta = (id) => ({ "p2p-ai/workspace_id": id });
// Every test has a deadline, so a server that never answers fails the test instead of
// hanging the run.
const test = (name, fn) => nodeTest(name, { timeout: 20000 }, fn);

test("handshake, tools/list, calls and workspace metadata", async () => {
  const c = start();
  const init = await c.req("initialize", { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "t", version: "1" } });
  assert.equal(init.result.protocolVersion, "2025-06-18");
  assert.equal(init.result.serverInfo.name, "p2p-fs-workspace");
  c.send({ jsonrpc: "2.0", method: "notifications/initialized" });
  const list = await c.req("tools/list", {});
  assert.equal(list.result.tools.length, 15);
  const ok = await c.req("tools/call", { name: "read_file", arguments: { path: "a.txt" }, _meta: meta("ws1") });
  assert.equal(ok.result.isError, false);
  assert.equal(ok.result.structuredContent.text, "alpha\n");
  assert.equal(JSON.parse(ok.result.content[0].text).text, "alpha\n");
  // No workspace, a traversal id, a private id and a linked workspace are all refused, each
  // for its own reason (read_file would succeed through the link if it were followed).
  for (const [m, code] of [[undefined, "invalid_argument"], [meta("../ws1"), "invalid_argument"], [meta(".hidden"), "invalid_argument"],
    [meta("ws-link"), "failed_precondition"], [meta("missing"), "not_found"]]) {
    const r = await c.req("tools/call", { name: "read_file", arguments: { path: "a.txt" }, _meta: m });
    assert.equal(r.result.isError, true);
    assert.equal(r.result.structuredContent.error.code, code, JSON.stringify(m));
  }
  const unknown = await c.req("tools/call", { name: "exec", arguments: {}, _meta: meta("ws1") });
  assert.equal(unknown.error.code, -32602);
  const nf = await c.req("nope", {});
  assert.equal(nf.error.code, -32601);
  c.end();
  assert.equal(await c.exited, 0);
});

test("older protocol versions get no structuredContent; unknown versions get the newest", async () => {
  const c = start();
  const init = await c.req("initialize", { protocolVersion: "2024-11-05", capabilities: {} });
  assert.equal(init.result.protocolVersion, "2024-11-05");
  const r = await c.req("tools/call", { name: "list_files", arguments: {}, _meta: meta("ws1") });
  assert.equal(r.result.structuredContent, undefined);
  c.end();
  await c.exited;
  const d = start();
  const i2 = await d.req("initialize", { protocolVersion: "1999-01-01", capabilities: {} });
  assert.equal(i2.result.protocolVersion, "2025-06-18");
  d.end();
  await d.exited;
});

test("calls before initialize and batches are refused", async () => {
  const c = start();
  const r = await c.req("tools/list", {});
  assert.equal(r.error.code, -32600);
  const call = await c.req("tools/call", { name: "read_file", arguments: { path: "a.txt" }, _meta: meta("ws1") });
  assert.equal(call.error.code, -32600);
  const batch = c.nextNull();
  c.send([{ jsonrpc: "2.0", id: 9, method: "ping" }]);
  assert.equal((await batch).error.code, -32600);
  c.end();
  await c.exited;
});

test("read-only flag refuses changes", async () => {
  const c = start(["--read-only"]);
  await c.req("initialize", { protocolVersion: "2025-06-18", capabilities: {} });
  const r = await c.req("tools/call", { name: "write_file", arguments: { path: "b.txt", text: "x" }, _meta: meta("ws1") });
  assert.equal(r.result.isError, true);
  assert.equal(r.result.structuredContent.error.code, "permission_denied");
  c.end();
  await c.exited;
});

test("an oversized message line ends the process", async () => {
  const c = start();
  await c.req("initialize", { protocolVersion: "2025-06-18", capabilities: {} });
  c.raw("x".repeat(9 * 1024 * 1024));
  assert.equal(await c.exited, 3);
});

test("a result over --max-output-bytes becomes an error", async () => {
  await writeFile(join(root, "ws1", "big.txt"), "y".repeat(4096));
  const c = start([], "2048");
  await c.req("initialize", { protocolVersion: "2025-06-18", capabilities: {} });
  const r = await c.req("tools/call", { name: "read_file", arguments: { path: "big.txt" }, _meta: meta("ws1") });
  assert.equal(r.result.isError, true);
  assert.equal(r.result.structuredContent.error.code, "resource_exhausted");
  c.end();
  await c.exited;
});

test("snapshots work under the permission model and live beside the workspace", async () => {
  await mkdir(join(root, "ws2"));
  await writeFile(join(root, "ws2", "a.txt"), "one\n");
  const c = start();
  await c.req("initialize", { protocolVersion: "2025-06-18", capabilities: {} });
  const snap = await c.req("tools/call", { name: "workspace_snapshot", arguments: { label: "start" }, _meta: meta("ws2") });
  assert.equal(snap.result.isError, false, JSON.stringify(snap.result));
  const id = snap.result.structuredContent.snapshot_id;
  // The store is a private folder of the root, not part of the workspace, and never a workspace.
  assert.deepEqual(await readdir(join(root, ".snap-ws2")), [id]);
  assert.deepEqual(await readdir(join(root, "ws2")), ["a.txt"]);
  const asWs = await c.req("tools/call", { name: "list_files", arguments: {}, _meta: meta(".snap-ws2") });
  assert.equal(asWs.result.structuredContent.error.code, "invalid_argument");
  // Another workspace has its own store.
  const other = await c.req("tools/call", { name: "workspace_snapshots", arguments: {}, _meta: meta("ws1") });
  assert.deepEqual(other.result.structuredContent.snapshots, []);
  await c.req("tools/call", { name: "write_file", arguments: { path: "a.txt", text: "two\n" }, _meta: meta("ws2") });
  const back = await c.req("tools/call", { name: "workspace_restore", arguments: { snapshot_id: id }, _meta: meta("ws2") });
  assert.equal(back.result.isError, false, JSON.stringify(back.result));
  assert.equal(await readFile(join(root, "ws2", "a.txt"), "utf8"), "one\n");
  const drop = await c.req("tools/call", { name: "workspace_snapshot_drop", arguments: { all: true }, _meta: meta("ws2") });
  assert.deepEqual(drop.result.structuredContent, { dropped: [id], kept: 0 });
  c.end();
  await c.exited;
});

test("a bad command line exits with code 2", async () => {
  const p = spawn(process.execPath, [join(kit, "server.mjs"), "--root", "relative"], { stdio: "ignore", env: {} });
  assert.equal(await new Promise((res) => p.on("exit", res)), 2);
});
