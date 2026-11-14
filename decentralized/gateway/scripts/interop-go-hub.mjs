// File: decentralized/gateway/scripts/interop-go-hub.mjs
// Purpose: end-to-end check of the TypeScript federation member against the REAL Go federation hub (not a fake): the hub
//   issues a token, the member joins, the hub admin approves it, a hub user's chat request is routed to the member and answered by
//   a mock Ollama node behind the member, and the member reads the hub's member list for its network map (DGW_HUB_ADMIN_URL) with a monitor key and changes
//   clusters through its own admin routes with the hub admin key (DGW_HUB_ADMIN_KEY_FILE). Run: node scripts/interop-go-hub.mjs <path-to-federation-hub-binary>
// INSECURE - DEV ONLY: throw-away self-signed certificate and keys in a temp folder; all listeners on 127.0.0.1.
import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, writeFileSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import http from "node:http";
import https from "node:https";
import { defaultConfig } from "p2p-gateway/config";
import { DecentralizedGateway } from "../dist/src/dgateway.js";
import { defaultDConfig } from "../dist/src/config.js";

const bin = process.argv[2];
if (!bin) { console.error("usage: node scripts/interop-go-hub.mjs <federation-hub binary>"); process.exit(2); }
const dir = mkdtempSync(path.join(tmpdir(), "interop-")); const ADMIN = "hub-admin-key-0123456789abcdef";
const cert = path.join(dir, "c.pem"), key = path.join(dir, "k.pem");
if (spawnSync("openssl", ["req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes", "-keyout", key, "-out", cert, "-days", "1",
  "-subj", "/CN=127.0.0.1", "-addext", "subjectAltName=IP:127.0.0.1"], { stdio: "ignore" }).status !== 0) { console.error("openssl failed"); process.exit(2); }
const ca = readFileSync(cert);
const free = () => new Promise((r) => { const s = http.createServer(); s.listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => r(p)); }); });
const [apiPort, memberPort] = [await free(), await free()];
const hub = spawn(bin, [], { stdio: ["ignore", "ignore", "pipe"], env: { ...process.env, GATEWAY_ADMIN_KEY: ADMIN, GATEWAY_SIGNING_KEY: "hub-sign-key-0123456789", GATEWAY_ID: "hub-1",
  GATEWAY_LISTEN: "127.0.0.1:" + apiPort, GATEWAY_FEDERATION_HUB_LISTEN: "127.0.0.1:" + memberPort, GATEWAY_TLS_CERT: cert, GATEWAY_TLS_KEY: key,
  GATEWAY_FEDERATION_HUB_KEY_FILE: path.join(dir, "hub.key"), GATEWAY_FEDERATION_HUB_MEMBERS_FILE: path.join(dir, "members.json"), GATEWAY_STATE_FILE: path.join(dir, "state.json") } });
let hubErr = ""; hub.stderr.on("data", (d) => { hubErr += d; });
const api = (method, p, body, bearer = ADMIN, extra = {}) => new Promise((resolve, reject) => {
  const data = body ? Buffer.from(JSON.stringify(body)) : null;
  const r = https.request({ method, hostname: "127.0.0.1", port: apiPort, path: p, ca, headers: { Authorization: "Bearer " + bearer, ...extra, ...(data ? { "Content-Type": "application/json", "Content-Length": data.length } : {}) } }, (res) => {
    const ch = []; res.on("data", (c) => ch.push(c)); res.on("end", () => { let j = null; try { j = JSON.parse(Buffer.concat(ch).toString()); } catch { /* not json */ } resolve({ status: res.statusCode, json: j }); });
  }); r.on("error", reject); r.end(data);
});
const until = async (f, ms = 30000) => { const t = Date.now(); for (;;) { const v = await f().catch(() => null); if (v) return v; if (Date.now() - t > ms) throw new Error("timeout"); await new Promise((r) => setTimeout(r, 200)); } };
let gw, mock, ok = false;
try {
  await until(async () => (await api("GET", "/v1/admin/federation/hub")).status === 200);
  const hubInfo = (await api("GET", "/v1/admin/federation/hub")).json;
  const hubKey = hubInfo.hub_public_key_hex;
  const tok = (await api("POST", "/v1/admin/federation/tokens", { label: "ts-member" })).json;
  const token = tok.token;
  if (!hubKey || !token) throw new Error("hub answers lacked key or token: " + JSON.stringify(Object.keys({ ...hubInfo, ...tok })));
  writeFileSync(path.join(dir, "token"), token + "\n", { mode: 0o600 });
  mock = http.createServer((req, res) => { const ch = []; req.on("data", (c) => ch.push(c)); req.on("end", () => {
    res.writeHead(200, { "Content-Type": "application/json" });
    if (req.url === "/api/tags") return res.end(JSON.stringify({ models: [{ name: "m1", digest: "a".repeat(64) }] }));
    const b = JSON.parse(Buffer.concat(ch).toString());
    res.end(JSON.stringify({ model: b.model, message: { role: "assistant", content: "member says: " + b.messages.at(-1).content }, done: true, done_reason: "stop", prompt_eval_count: 4, eval_count: 6 }));
  }); });
  await new Promise((r) => mock.listen(0, "127.0.0.1", r));
  const gcfg = defaultConfig(); gcfg.adminKey = "member-admin-key-0123456789"; gcfg.signingKey = "member-sign"; gcfg.ollamaUrl = `http://127.0.0.1:${mock.address().port}`;
  // The member also reads the hub for its network map (DGW_HUB_ADMIN_URL) with a read-only monitor key, and may change
  // clusters with the hub admin key (DGW_HUB_ADMIN_KEY_FILE); both from owner-only files.
  const mon = (await api("POST", "/v1/admin/keys", { name: "site", role: "monitor" })).json;
  const monitorKey = mon?.key ?? mon?.api_key ?? mon?.secret;
  if (!monitorKey) throw new Error("hub did not create a monitor key");
  const denied = await api("POST", "/v1/admin/federation/tokens", { label: "x" }, monitorKey);
  if (denied.status !== 403) throw new Error("monitor key was allowed to create a token: " + denied.status);
  console.log("OK: the hub's monitor key is refused for admin changes (403)");
  const userKey = (await api("POST", "/v1/admin/keys", { name: "hub-user", role: "user", min_trust: "trusted" })).json;
  const secret = userKey.key ?? userKey.api_key ?? userKey.secret;
  // The site's pool key (DGW_HUB_USER_KEY_FILE): a second hub user key, so project chats reach the pool as a hub user.
  const poolKey = (await api("POST", "/v1/admin/keys", { name: "site-pool", role: "user", min_trust: "trusted" })).json;
  writeFileSync(path.join(dir, "hub-pool.key"), (poolKey.key ?? poolKey.api_key ?? poolKey.secret) + "\n", { mode: 0o600 });
  writeFileSync(path.join(dir, "hub-monitor.key"), monitorKey + "\n", { mode: 0o600 });
  writeFileSync(path.join(dir, "hub-admin.key"), ADMIN + "\n", { mode: 0o600 });
  gw = new DecentralizedGateway(gcfg, { ...defaultDConfig(), hub: { url: `https://127.0.0.1:${apiPort}`, keyFile: path.join(dir, "hub-monitor.key"), adminKeyFile: path.join(dir, "hub-admin.key"), caFile: cert,
    pool: { mode: "always", userKeyFile: path.join(dir, "hub-pool.key"), secretFile: path.join(dir, "pool.secret") } }, projectsDir: path.join(dir, "projects"), federation: { hubUrl: `https://127.0.0.1:${memberPort}`, tokenFile: path.join(dir, "token"), keyFile: path.join(dir, "member.key"),
    hubKeys: [hubKey], caFile: cert, minNodeTrust: "trusted", maxConcurrent: 2, monthlyTokens: 100000, models: [] } });
  const gwPort = await gw.listen(0, "127.0.0.1");
  const member = await until(async () => (await api("GET", "/v1/admin/federation/members")).json?.data?.[0] ?? (await api("GET", "/v1/admin/federation/members")).json?.members?.[0]);
  const mid = member.member_id ?? member.id;
  console.log("member joined, pending:", mid);
  const ap = await api("POST", "/v1/admin/federation/members/approve", { member_id: mid, trust: "trusted" });
  if (ap.status !== 200) throw new Error("approve failed " + ap.status);
  const answer = await until(async () => { const r = await api("POST", "/v1/chat/completions", { model: "m1", messages: [{ role: "user", content: "hello hub" }] }, secret, { "X-P2P-Project": "0123456789abcdef0123456789abcdef" }); return r.status === 200 ? r.json : null; }, 30000);
  const text = answer.choices[0].message.content;
  if (text !== "member says: hello hub") throw new Error("unexpected answer: " + text);
  console.log("OK: hub user request was answered through the TypeScript member:", text);
  // Network map data: the member reads the real hub's member list server-side and finds itself in it.
  const mapView = await until(async () => {
    const r = await fetch(`http://127.0.0.1:${gwPort}/v1/admin/hub`, { headers: { Authorization: "Bearer " + gcfg.adminKey } });
    const j = await r.json(); return j.ok && j.members?.some((m) => m.member_id === j.self_member_id && m.connected) ? j : null;
  }, 20000);
  if (JSON.stringify(mapView).includes(ADMIN) || JSON.stringify(mapView).includes(monitorKey)) throw new Error("hub key leaked into the hub view");
  console.log(`OK: network map sees hub ${mapView.hub.hub_id} with ${mapView.members.length} member(s), including this gateway (${mapView.members.find((m) => m.member_id === mapView.self_member_id).trust})`);
  // Clusters through the site: create, move this gateway in, see it on the map, and the hub's 409 for a non-empty delete.
  const site = (m, p, b) => fetch(`http://127.0.0.1:${gwPort}${p}`, { method: m, headers: { Authorization: "Bearer " + gcfg.adminKey, "Content-Type": "application/json" }, ...(b ? { body: JSON.stringify(b) } : {}) });
  for (const [m, p, b] of [["POST", "/v1/admin/hub/clusters", { name: "eu-west", label: "EU west" }], ["POST", "/v1/admin/hub/members/cluster", { member_id: mid, cluster: "eu-west" }], ["PATCH", "/v1/admin/hub/clusters/eu-west", { label: "Europe west" }]]) {
    const r = await site(m, p, b); if (r.status !== 200) throw new Error(`${m} ${p} answered ${r.status}: ${await r.text()}`);
  }
  const del = await site("DELETE", "/v1/admin/hub/clusters/eu-west");
  if (del.status !== 409) throw new Error("deleting a cluster with members answered " + del.status);
  const after = await (await site("GET", "/v1/admin/hub")).json();
  const c = after.clusters?.find((x) => x.name === "eu-west"), me = after.members.find((m) => m.member_id === mid);
  if (!after.can_edit_clusters || c?.label !== "Europe west" || !c.members.includes(mid) || me?.cluster !== "eu-west" || me.kind !== "decentralized") throw new Error("cluster not on the map: " + JSON.stringify({ c, cluster: me?.cluster, kind: me?.kind }));
  console.log(`OK: cluster eu-west created, relabelled and joined through the site; the hub refused to delete it while it has members (${(await del.json()).error.message}); this gateway shows as kind ${me.kind}`);
  // Pool request: a project chat on the site goes to the hub's pool as a hub user with the project pseudonym; the hub
  // routes it to a member (this gateway's member link) and the answer comes back marked hub-pool.
  const siteUser = await (await site("POST", "/v1/admin/keys", { name: "site-user", min_trust: "trusted" })).json();
  const asUser = (p, b) => fetch(`http://127.0.0.1:${gwPort}${p}`, { method: "POST", headers: { Authorization: "Bearer " + siteUser.key, "Content-Type": "application/json" }, body: JSON.stringify(b) });
  const prj = await (await asUser("/v1/projects", { name: "Pool demo", instructions: "be brief" })).json();
  const pr = await asUser("/v1/chat/completions", { project: prj.id, model: "m1", messages: [{ role: "user", content: "hello pool" }] });
  const pj = await pr.json();
  if (pr.status !== 200 || pr.headers.get("x-p2p-route") !== "hub-pool" || pj.choices?.[0]?.message?.content !== "member says: hello pool") throw new Error("pool request failed: " + pr.status + " " + JSON.stringify(pj).slice(0, 300));
  console.log("OK: a project chat was answered by the hub's pool (X-P2P-Route hub-pool):", pj.choices[0].message.content);
  // Project pin: the web admin pins the project to cluster eu-west (this member's cluster); the hub reads
  // X-P2P-Project-Cluster and still answers through the member.
  const pinR = await fetch(`http://127.0.0.1:${gwPort}/v1/admin/hub/projects/${prj.id}/cluster`, { method: "PUT", headers: { Authorization: "Bearer " + gcfg.adminKey, "Content-Type": "application/json" }, body: JSON.stringify({ cluster: "eu-west" }) });
  if (pinR.status !== 200) throw new Error("pin failed " + pinR.status);
  const pr2 = await asUser("/v1/chat/completions", { project: prj.id, model: "m1", messages: [{ role: "user", content: "pinned hello" }] });
  const pj2 = await pr2.json();
  if (pr2.status !== 200 || pj2.choices?.[0]?.message?.content !== "member says: pinned hello") throw new Error("pinned pool request failed: " + pr2.status + " " + JSON.stringify(pj2).slice(0, 200));
  console.log("OK: the project pinned to cluster eu-west was answered by the hub's pool with X-P2P-Project-Cluster");
  const after2 = await until(async () => { const j = await (await site("GET", "/v1/admin/hub")).json(); return j.placement?.projects === 2 ? j : null; }, 20000);
  if (JSON.stringify(after2).includes(prj.id)) throw new Error("project id reached the hub view");
  console.log("OK: the hub now counts 2 projects (the pseudonym of the site's project, not its id)");
  // Placement: the hub counted the project pseudonym sent with the chat; the site shows it, and the what-if mirror agrees.
  const pl = after.placement, mine = pl?.members.find((m) => m.member_id === mid);
  if (!pl || pl.projects !== 1 || !mine?.eligible || mine.projects !== 1 || JSON.stringify(after).includes("0123456789abcdef0123456789abcdef")) throw new Error("placement not as expected: " + JSON.stringify(pl));
  const w = await (await site("GET", "/v1/admin/hub/what-if?projects=50")).json();
  if (w.projects !== 50 || w.members[0]?.member_id !== mid || w.members[0].projects !== 50) throw new Error("what-if not as expected: " + JSON.stringify(w));
  console.log(`OK: hub placement shows ${pl.projects} project on this gateway (power ${mine.power}); what-if for 50 projects places all 50 on it; no pseudonym in the view`);
  ok = true;
} catch (e) { console.error("FAILED:", e.message); console.error(hubErr.split("\n").slice(-15).join("\n")); }
finally {
  await gw?.close(); mock?.close();
  await new Promise((r) => { hub.once("exit", r); hub.kill(); setTimeout(r, 3000); }); // let the hub stop writing before the folder goes
  try { rmSync(dir, { recursive: true, force: true }); } catch { /* temp folder: the OS cleans it */ }
  process.exit(ok ? 0 : 1);
}
