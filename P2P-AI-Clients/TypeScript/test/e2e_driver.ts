/**
 * e2e_driver.ts -- drives the TypeScript client against a real gateway for scripts/client_sdk_e2e.py
 * (--client typescript; docs/commands/client-sdk-e2e.md). Not a unit test: `npm test` does not run it.
 *
 * Inputs: P2P_AI_URL, P2P_AI_KEY_FILE (0600 file holding the user key), P2P_AI_CA_FILE and P2P_AI_MODEL
 * from the environment the script builds. Output: one JSON line per check {"name", "ok", "detail"}.
 * SECURITY: the key is read from the file and never printed (CWE-532); details hold statuses and counts,
 * not secrets. Exit code 0 always (the Python script decides from the lines), 2 on missing settings.
 */
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { Writable } from "node:stream";

import { APIError, Client, InvalidIdError } from "../src/index.js";

const env = process.env;
const url = env.P2P_AI_URL ?? "";
const keyFile = env.P2P_AI_KEY_FILE ?? "";
const ca = env.P2P_AI_CA_FILE ?? "";
const model = env.P2P_AI_MODEL ?? "";
if (!url || !keyFile || !ca || !model) {
  console.error("e2e_driver: P2P_AI_URL, P2P_AI_KEY_FILE, P2P_AI_CA_FILE and P2P_AI_MODEL are required");
  process.exit(2);
}
const key = readFileSync(keyFile, "utf8").trim();

function report(name: string, ok: boolean, detail = ""): void {
  console.log(JSON.stringify({ name, ok, detail }));
}

async function check(name: string, fn: () => Promise<[boolean, string?]>): Promise<void> {
  try {
    const [ok, detail] = await fn();
    report(name, ok, detail ?? "");
  } catch (e) {
    report(name, false, e instanceof Error ? e.message.slice(0, 200) : "error");
  }
}

function sink(): { w: Writable; bytes: () => Buffer } {
  const parts: Buffer[] = [];
  return { w: new Writable({ write: (c, _e, cb) => { parts.push(c); cb(); } }), bytes: () => Buffer.concat(parts) };
}

const c = new Client(url, key, { caFile: ca, userAgent: "client-sdk-e2e" });
await check("health over verified TLS", async () => {
  const h = await c.health();
  return [h.status === "ok" && h.nodes_online === 1, JSON.stringify(h)];
});
await check("models lists the node's model", async () => [(await c.models()).some((m) => m.id === model)]);
await check("model(id) returns the catalog entry", async () => [(await c.model(model)).id === model]);
await check("chat: the node's answer and usage", async () => {
  const r = await c.chat({ model, messages: [{ role: "user", content: "say hi" }] });
  return [r.choices[0]?.message.content === "hi there" && (r.usage?.total_tokens ?? 0) > 0, String(r.choices[0]?.message.content)];
});
await check("chatStream: chunks until [DONE]", async () => {
  let text = "";
  let n = 0;
  for await (const ch of c.chatStream({ model, messages: [{ role: "system", content: "brief" }, { role: "user", content: "q" }] })) {
    text += ch.choices[0]?.delta.content ?? "";
    n++;
  }
  return [text === "hi there" && n >= 2, `${n} chunks: ${text}`];
});
await check("embeddings: one vector per input", async () => {
  const r = await c.embeddings({ model, input: ["abcd", "ab"] });
  return [r.data.length === 2 && r.data[0].embedding[0] === 4 && r.data[1].embedding[0] === 2, JSON.stringify(r.data.map((d) => d.embedding.slice(0, 3)))];
});
await check("usage: requests and the key's cap", async () => {
  const u = await c.usage();
  return [u.requests >= 3 && u.monthly_cap === 100000, `${u.requests} requests`];
});
const content = Buffer.from("ts client e2e " + Date.now());
let fid = "";
await check("uploadFile, then file(): the gateway's SHA-256 matches", async () => {
  const f = await c.uploadFile("ts-notes.txt", content);
  fid = f.id;
  const rec = await c.file(fid);
  return [rec.sha256 === createHash("sha256").update(content).digest("hex") && rec.filename === "ts-notes.txt", rec.state];
});
await check("files lists the upload", async () => [(await c.files()).some((f) => f.id === fid)]);
await check("downloadFile: the same bytes, checked against the ETag", async () => {
  const s = sink();
  const n = await c.downloadFile(fid, s.w);
  return [n === content.length && s.bytes().equals(content), `${n} bytes`];
});
await check("deleteFile, then 404", async () => {
  await c.deleteFile(fid);
  try {
    await c.file(fid);
    return [false, "still there"];
  } catch (e) {
    return [e instanceof APIError && e.status === 404, String(e)];
  }
});
let pid = "";
await check("createProject / projects / project / deleteProject", async () => {
  const p = await c.createProject("ts-demo", "made by client_sdk_e2e");
  pid = p.id;
  const listed = (await c.projects()).some((x) => x.id === pid && x.role === "owner");
  const got = (await c.project(pid)).name === "ts-demo";
  await c.deleteProject(pid);
  const gone = !(await c.projects()).some((x) => x.id === pid);
  return [listed && got && gone, `${listed} ${got} ${gone}`];
});
await check("raw: a route without a typed method", async () => {
  const r = await c.raw("GET", "/v1/toolkits");
  return [typeof r === "object" && r !== null];
});
await check("without the CA file the certificate is refused", async () => {
  const bare = new Client(url, key);
  try {
    await bare.health();
    return [false, "accepted"];
  } catch (e) {
    return [e instanceof Error && /certificate/i.test(e.message), e instanceof Error ? e.message.slice(0, 120) : ""];
  } finally {
    bare.close();
  }
});
await check("a wrong key gets 401", async () => {
  const w = new Client(url, "p2p-" + "0".repeat(40), { caFile: ca });
  try {
    await w.usage();
    return [false, "accepted"];
  } catch (e) {
    return [e instanceof APIError && e.status === 401, String(e)];
  } finally {
    w.close();
  }
});
await check("an id with a path is refused before any request", async () => {
  try {
    await c.file("../admin");
    return [false, "accepted"];
  } catch (e) {
    return [e instanceof InvalidIdError];
  }
});
c.close();
