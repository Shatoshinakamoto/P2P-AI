// File: decentralized/protocol/tests/placement.test.ts
// Purpose: checks the TypeScript placement mirror against the shared vectors the Go hub is tested with
//   (vectors/placement.json): u values, full order with scores (within 1e-12 relative) and the placed members, exactly.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { place, placeEligible, placeOrder, placeU } from "../src/placement.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const V = JSON.parse(readFileSync(path.join(here, "..", "..", "vectors", "placement.json"), "utf8"));
const close = (a: number, b: number) => a === b || Math.abs(a - b) <= 1e-12 * Math.max(Math.abs(a), Math.abs(b));

test("placement vectors: u values", () => {
  assert.equal(V.tag, "p2p-place-v1"); assert.ok(V.u.length >= 3);
  for (const x of V.u) assert.ok(close(placeU(x.project, x.member_id), x.u), `${x.project}/${x.member_id}: ${placeU(x.project, x.member_id)} vs ${x.u}`);
});

test("placement vectors: order, scores and placed members for every case", () => {
  assert.ok(V.cases.length >= 8);
  for (const c of V.cases) for (const p of c.placements) {
    const order = placeOrder(p.project, placeEligible(c.members, c.pin));
    assert.deepEqual(order.map((o) => o.member_id), p.order.map((o: any) => o.member_id), `${c.name} ${p.project} order`);
    order.forEach((o, i) => assert.ok(close(o.score, p.order[i].score), `${c.name} ${p.project} score ${o.member_id}`));
    assert.deepEqual(place(p.project, c.members, c.projects, c.pin), p.placed, `${c.name} ${p.project} placed`);
  }
});

test("placement: N below 1 counts as 1, an empty pool places nothing", () => {
  const ms = [{ member_id: "a", slots: 4, reliability: 1, online: true, approved: true, cluster: "" }, { member_id: "b", slots: 4, reliability: 1, online: true, approved: true, cluster: "" }, { member_id: "c", slots: 4, reliability: 1, online: true, approved: true, cluster: "" }];
  assert.deepEqual(place("p", ms, 0), place("p", ms, 1)); assert.equal(place("p", ms, 1).length, 3);
  assert.deepEqual(place("p", [], 5), []); assert.deepEqual(place("p", ms, 5, "nope"), []);
});
