// run_job / cancel_run forwarding to a p2psandbox runner (src/sandbox.ts), against a fake runner on a Unix socket.
//
// Security coverage: deny by default without sandbox_socket; DISABLED and the mode's origin rule refuse; a
// public-network job needs serve_public_network while cancel_run does not; the signed envelope reaches the runner
// unchanged; one job at a time; workspace snapshots are refused (not advertised); inputs by reference (inputs_v1) are
// checked before any download, fetched with the session token and grant, checked by size and SHA-256, retried on a
// busy gateway and passed to the runner unchanged, while a changed or revoked input never reaches it; oversized,
// non-JSON and unknown-code runner answers become fixed errors; an unreachable runner is "unavailable"; a bad
// sandbox_socket is a config error.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { mkdtempSync, rmSync } from "node:fs";
import path from "node:path";
import { parse, ConfigError } from "../src/config.js";
import { Node } from "../src/node.js";
import { createHash } from "node:crypto";
import { setMaxRetryWaitMs, setMaxRunResponse, wallTimeoutMs } from "../src/sandbox.js";
import { MockGateway, MockOllama, waitFor } from "./mocks.js";

process.env.P2P_NODE_GPU_PROBE = "0";
const unix = process.platform !== "win32";
const cmd = (id: string, type: string, body: any) => ({ command_id: id, type, [type]: body });
const job = (extra: any = {}) => ({ job_id: "j1", wall_s: 30, steps: [{ argv: ["true"] }], ...extra });
const INFO = { runner_version: "test", network: "none", features: ["inputs_v1"], platform: { capabilities_version: 1 } };

class FakeRunner {
  seen: [string, any][] = []; hold?: Promise<void>; release?: () => void;
  reply: Record<string, [number, string]> = {
    "/v1/sandbox/run": [200, JSON.stringify({ ok: true, evidence: { status: "succeeded" }, artifact_zip_b64: "UEs=" })],
    "/v1/sandbox/cancel": [200, '{"ok": true, "cancelled": true}'] };
  srv = http.createServer((req, res) => {
    const chunks: Buffer[] = [];
    req.on("data", (c) => chunks.push(c));
    req.on("end", async () => {
      if (req.method === "GET") { res.writeHead(200, { "Content-Type": "application/json" }); return res.end(JSON.stringify(INFO)); }
      this.seen.push([req.url ?? "", JSON.parse(Buffer.concat(chunks).toString())]);
      if (this.hold) await this.hold;
      const [s, b] = this.reply[req.url ?? ""]; res.writeHead(s, { "Content-Type": "application/json" }); res.end(b);
    });
  });
  constructor(public sock: string) {}
  start() { return new Promise<this>((r) => this.srv.listen(this.sock, () => r(this))); }
  block() { this.hold = new Promise((r) => { this.release = () => { this.hold = undefined; r(); }; }); }
  close() { this.release?.(); this.srv.closeAllConnections(); return new Promise<void>((r) => this.srv.close(() => r())); }
}

async function env(fn: (gw: MockGateway, r: FakeRunner, make: (over?: any) => Node) => Promise<void>) {
  const dir = mkdtempSync("/tmp/sbx"); // short: a Unix socket path is at most about 100 bytes
  const gw = await new MockGateway().start();
  const ol = await new MockOllama({ "llama3.2:1b": "1".repeat(64) }).start();
  const r = await new FakeRunner(path.join(dir, "s.sock")).start();
  const nodes: Node[] = []; let k = 0;
  const make = (over: any = {}) => {
    const n = new Node(parse(JSON.stringify({ node_name: "t", gateway_url: gw.url, gateway_id: "gw-1", gateway_public_key_hex: gw.pub.toString("hex"),
      identity_key_file: path.join(dir, "k" + k++), ollama_url: ol.url, status_listen: "", hardware: { cpu_cores: 4, ram_gb: 16, gpus: [] },
      max_cpu_util_pct: 100, max_ram_util_pct: 100, sandbox_socket: r.sock, ...over })));
    nodes.push(n); return n;
  };
  try { await fn(gw, r, make); } finally {
    nodes.forEach((n) => n.shutdown()); await r.close(); await gw.close(); await ol.close(); rmSync(dir, { recursive: true, force: true });
  }
}

test("capabilities carry the runner record and node_features inputs_v1", { skip: !unix }, () => env(async (gw, r, make) => {
  const n = make(); await n.cycle();
  assert.equal(gw.capabilities.sandbox.network, "none");
  assert.deepEqual(gw.capabilities.sandbox.node_features, ["inputs_v1"]);
}));

test("run_job forwards the signed envelope unchanged; cancel_run too", { skip: !unix }, () => env(async (gw, r, make) => {
  const n = make(); await n.cycle();
  gw.send(cmd("r1", "run_job", job())); const sent = gw.queue[gw.queue.length - 1];
  await n.cycle(); await n.sandboxWork;
  assert.equal(gw.results.r1.ok, true);
  assert.deepEqual(gw.results.r1.result, { evidence: { status: "succeeded" }, artifact_zip_b64: "UEs=" });
  assert.deepEqual(r.seen[0], ["/v1/sandbox/run", { envelope: sent }]);
  gw.send(cmd("c1", "cancel_run", { job_id: "j1" })); await n.cycle(); await n.sandboxWork;
  assert.deepEqual(gw.results.c1, { command_id: "c1", ok: true, result: { cancelled: true } });
}));

test("refusals: no socket, mode, origin, public network, workspace", { skip: !unix }, () => env(async (gw, r, make) => {
  const off = make({ sandbox_socket: "" }); await off.cycle();
  assert.equal(gw.capabilities.sandbox, undefined);
  gw.send(cmd("a", "run_job", job())); gw.send(cmd("b", "cancel_run", { job_id: "j1" })); await off.cycle();
  assert.deepEqual(gw.results.a.error, { code: "permission_denied", message: "sandbox_disabled" });
  assert.equal(gw.results.b.error.message, "sandbox_disabled");
  const n = make({ mode: "ADMIN_ONLY" }); await n.cycle();
  gw.send(cmd("o", "run_job", job({ origin: "owner" })));
  gw.send(cmd("p", "run_job", job({ origin: "public_network" })));
  gw.send(cmd("w", "run_job", job({ origin: "admin", workspace: { project_id: "p" } })));
  await n.cycle();
  assert.equal(gw.results.o.error.message, "origin_denied");
  assert.equal(gw.results.p.error.message, "origin_denied");
  assert.equal(gw.results.w.error.code, "failed_precondition");
  assert.equal(r.seen.length, 0);
  gw.send(cmd("pc", "cancel_run", { job_id: "j1", origin: "public_network" })); await n.cycle(); await n.sandboxWork;
  assert.equal(gw.results.pc.ok, true);
}));

test("one job at a time", { skip: !unix }, () => env(async (gw, r, make) => {
  const n = make(); await n.cycle();
  r.block();
  gw.send(cmd("r1", "run_job", job())); await n.cycle();
  assert.ok(await waitFor(() => r.seen.length === 1));
  const first = n.sandboxWork;
  gw.send(cmd("r2", "run_job", job({ job_id: "j2" }))); await n.cycle();
  assert.deepEqual(gw.results.r2.error, { code: "resource_exhausted", message: "sandbox busy" });
  r.release!(); await first;
  assert.equal(gw.results.r1.ok, true);
}));

test("runner answers are bounded and error codes allow-listed", { skip: !unix }, () => env(async (gw, r, make) => {
  const n = make(); await n.cycle();
  const cases: [[number, string], [string, string]][] = [
    [[200, "not json"], ["internal", "sandbox answer invalid"]],
    [[400, JSON.stringify({ ok: false, error: { code: "evil_code", message: "x".repeat(300) } })], ["internal", "sandbox refused the job"]],
    [[403, '{"ok": false, "error": {"code": "replay", "message": "replay"}}'], ["replay", "replay"]]];
  for (const [i, [reply, want]] of cases.entries()) {
    r.reply["/v1/sandbox/run"] = reply;
    gw.send(cmd("r" + i, "run_job", job({ job_id: "j" + i }))); await n.cycle(); await n.sandboxWork;
    assert.deepEqual(gw.results["r" + i].error, { code: want[0], message: want[1] });
  }
  setMaxRunResponse(64);
  try {
    r.reply["/v1/sandbox/run"] = [200, JSON.stringify({ ok: true, evidence: "y".repeat(200) })];
    gw.send(cmd("big", "run_job", job({ job_id: "jb" }))); await n.cycle(); await n.sandboxWork;
    assert.deepEqual(gw.results.big.error, { code: "internal", message: "sandbox answer too large" });
  } finally { setMaxRunResponse(96 << 20); }
}));

test("an unreachable runner is unavailable and not advertised", { skip: !unix }, () => env(async (gw, r, make) => {
  const n = make({ sandbox_socket: path.join(path.dirname(r.sock), "missing.sock") }); await n.cycle();
  assert.equal(gw.capabilities.sandbox, undefined);
  gw.send(cmd("r", "run_job", job())); await n.cycle(); await n.sandboxWork;
  assert.deepEqual(gw.results.r.error, { code: "unavailable", message: "sandbox unreachable" });
}));

test("bad sandbox_socket values are config errors", () => {
  for (const bad of ["relative.sock", "/" + "a".repeat(100), 5, "/a\0b"]) {
    assert.throws(() => parse(JSON.stringify({ node_name: "t", gateway_url: "http://127.0.0.1:1", gateway_id: "gw-1", gateway_public_key_hex: "0".repeat(64), sandbox_socket: bad })), ConfigError, String(bad));
  }
  assert.equal(wallTimeoutMs({ wall_s: 60 }), 90_000);
  for (const bad of [undefined, 0, -1, 3601, true, "60"]) assert.equal(wallTimeoutMs({ wall_s: bad }), 3_630_000);
});

// ---- inputs by reference (inputs_v1) ----
const GRANT = "a".repeat(64);
const sha = (b: Buffer) => createHash("sha256").update(b).digest("hex");
const fid = (i: number) => String(i).padStart(32, "0");
/** One signed input entry for `data` served as file `i`. */
const ref = (i: number, data: Buffer, over: any = {}) => ({ path: "in/f" + i, sha256: sha(data), bytes: data.length, file_id: fid(i), ...over });

test("inputs are downloaded, checked and passed to the runner", { skip: !unix }, () => env(async (gw, r, make) => {
  const a = Buffer.from("hello"), b = Buffer.alloc(0);
  gw.files = { [fid(1)]: a, [fid(2)]: b }; gw.fileGrant = GRANT;
  const n = make(); await n.cycle();
  gw.send(cmd("r1", "run_job", job({ inputs: [ref(1, a), ref(2, b)], input_grant: GRANT }))); const sent = gw.queue[gw.queue.length - 1];
  await n.cycle(); await n.sandboxWork;
  assert.equal(gw.results.r1.ok, true, JSON.stringify(gw.results.r1));
  assert.deepEqual(r.seen[0], ["/v1/sandbox/run", { envelope: sent, input_data: [a.toString("base64"), ""] }]);
  assert.deepEqual(gw.fileRequests, [[fid(1), GRANT], [fid(2), GRANT]]);
}));

test("a changed or revoked input never reaches the runner", { skip: !unix }, () => env(async (gw, r, make) => {
  const a = Buffer.from("hello");
  gw.files = { [fid(1)]: a, [fid(3)]: Buffer.from("hello!") }; gw.fileGrant = GRANT;
  const n = make(); await n.cycle();
  const cases: [string, any][] = [
    ["digest", job({ inputs: [ref(1, a, { sha256: "b".repeat(64) })], input_grant: GRANT })],
    ["bigger", job({ inputs: [ref(3, a)], input_grant: GRANT })],
    ["grant", job({ inputs: [ref(1, a)], input_grant: "c".repeat(64) })],
    ["gone", job({ inputs: [ref(9, a)], input_grant: GRANT })]];
  for (const [id, body] of cases) {
    gw.send(cmd(id, "run_job", body)); await n.cycle(); await n.sandboxWork;
    assert.deepEqual(gw.results[id].error, { code: "aborted", message: "a run input changed or is no longer granted" }, id);
  }
  gw.fileStatus = [500];
  gw.send(cmd("e", "run_job", job({ inputs: [ref(1, a)], input_grant: GRANT }))); await n.cycle(); await n.sandboxWork;
  assert.deepEqual(gw.results.e.error, { code: "unavailable", message: "run inputs could not be downloaded" });
  assert.equal(r.seen.length, 0);
}));

test("a busy gateway is retried, then given up", { skip: !unix }, () => env(async (gw, r, make) => {
  setMaxRetryWaitMs(30);
  try {
    const a = Buffer.from("x"); gw.files = { [fid(1)]: a }; gw.fileGrant = GRANT;
    const n = make(); await n.cycle();
    gw.fileStatus = [503, 429];
    gw.send(cmd("ok", "run_job", job({ inputs: [ref(1, a)], input_grant: GRANT }))); await n.cycle(); await n.sandboxWork;
    assert.equal(gw.results.ok.ok, true);
    assert.equal(gw.fileRequests.length, 3);
    gw.fileRequests = []; gw.fileStatus = [503, 503, 503, 503, 503, 503];
    gw.send(cmd("busy", "run_job", job({ job_id: "j2", inputs: [ref(1, a)], input_grant: GRANT }))); await n.cycle(); await n.sandboxWork;
    assert.deepEqual(gw.results.busy.error, { code: "unavailable", message: "run inputs could not be downloaded" });
    assert.equal(gw.fileRequests.length, 5);
    assert.equal(r.seen.length, 1);
  } finally { setMaxRetryWaitMs(30_000); }
}));

test("bad input lists are refused before any download", { skip: !unix }, () => env(async (gw, r, make) => {
  const one = { path: "a", sha256: "0".repeat(64), bytes: 1, file_id: fid(1) };
  const cases: [any, string][] = [
    [{ inputs: "x", input_grant: GRANT }, "inputs must be a list of at most 256"],
    [{ inputs: Array(257).fill(one), input_grant: GRANT }, "inputs must be a list of at most 256"],
    [{ inputs: [one] }, "input_grant is invalid"],
    [{ inputs: [one], input_grant: "A".repeat(64) }, "input_grant is invalid"],
    [{ inputs: [5], input_grant: GRANT }, "inputs[] must be objects"],
    [{ inputs: [{ ...one, bytes: -1 }], input_grant: GRANT }, "inputs[].bytes is invalid"],
    [{ inputs: [{ ...one, bytes: 1.5 }], input_grant: GRANT }, "inputs[].bytes is invalid"],
    [{ inputs: [{ ...one, bytes: "1" }], input_grant: GRANT }, "inputs[].bytes is invalid"],
    [{ inputs: [{ ...one, sha256: "0".repeat(63) }], input_grant: GRANT }, "inputs[] has an invalid sha256 or file_id"],
    [{ inputs: [{ ...one, file_id: "../x" }], input_grant: GRANT }, "inputs[] has an invalid sha256 or file_id"],
    [{ inputs: [{ ...one, bytes: 40 << 20 }, { ...one, bytes: 40 << 20 }], input_grant: GRANT }, "inputs are larger than this node accepts"]];
  const n = make(); await n.cycle();
  for (const [i, [extra, msg]] of cases.entries()) {
    gw.send(cmd("b" + i, "run_job", job(extra))); await n.cycle();
    assert.deepEqual(gw.results["b" + i]?.error, { code: "invalid_argument", message: msg }, String(i));
  }
  assert.equal(gw.fileRequests.length, 0);
  assert.equal(r.seen.length, 0);
}));

test("no or empty inputs need no grant and send no input_data", { skip: !unix }, () => env(async (gw, r, make) => {
  const n = make(); await n.cycle();
  gw.send(cmd("e", "run_job", job({ inputs: [] }))); await n.cycle(); await n.sandboxWork;
  gw.send(cmd("n", "run_job", job({ job_id: "j2", inputs: null }))); await n.cycle(); await n.sandboxWork;
  assert.equal(gw.results.e.ok, true); assert.equal(gw.results.n.ok, true);
  assert.equal(r.seen.length, 2);
  for (const [, req] of r.seen) assert.equal("input_data" in req, false);
}));

test("an expired session makes the node register again", { skip: !unix }, () => env(async (gw, r, make) => {
  const a = Buffer.from("x"); gw.files = { [fid(1)]: a }; gw.fileGrant = GRANT;
  const n = make(); await n.cycle();
  gw.fileStatus = [401];
  gw.send(cmd("x", "run_job", job({ inputs: [ref(1, a)], input_grant: GRANT }))); await n.cycle(); await n.sandboxWork;
  assert.deepEqual(gw.results.x.error, { code: "unavailable", message: "gateway session expired" });
  assert.equal(n.registered, false);
  await n.cycle();
  assert.equal(n.registered, true);
  assert.equal(r.seen.length, 0);
}));
