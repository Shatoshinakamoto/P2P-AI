// File: decentralized/protocol/src/placement.ts
// Purpose: TypeScript mirror of the federation hub's project placement (docs/features/federation-design.md section 9.4;
//   Go: P2P-AI-Gateways/Go/internal/gateway/federation_hub_place.go). Weighted rendezvous hashing: each project is placed on
//   the eligible member gateways with the smallest score -ln(u)/power until it has at least two (failover) and its share of
//   the pool's power, or eight. The Federation Hub site uses it for the "what if" view; the hub's own answer stays the
//   authority. Checked against the shared vectors in decentralized/protocol/vectors/placement.json.
// Inputs: member records (from the hub view, already allow-list shaped) and project names. Outputs: ordered member ids.
// Security controls: pure and bounded (no I/O); SHA-256 from node:crypto (vetted, FIPS-capable, NIST SP 800-131A); u is
//   computed with BigInt so all 64 bits are used exactly as in Go before the one rounding to a double. Callers bound the
//   number of members and projects (CWE-400).
// Dependencies: node:crypto only.
import { createHash } from "node:crypto";

export const PLACE_TAG = "p2p-place-v1";
export const PLACE_MIN_REL = 0.2, PLACE_K_MIN = 2, PLACE_K_MAX = 8;

/** One member as placement sees it. slots: reported max_concurrent (0-64); reliability 0-1. */
export interface PlaceMember { member_id: string; slots: number; reliability: number; online: boolean; approved: boolean; cluster: string }
export interface PlaceScored { member_id: string; power: number; score: number }

/** The member's uniform draw for a project: (first 8 bytes of SHA-256(tag 0 project 0 member) big-endian + 0.5) / 2^64. */
export function placeU(project: string, member: string): number {
  const h = createHash("sha256").update(PLACE_TAG).update(Buffer.from([0])).update(project, "utf8").update(Buffer.from([0])).update(member, "utf8").digest();
  // Number(BigInt) rounds to nearest-even like Go's float64(uint64); + 0.5 and / 2^64 then run in doubles, as in Go.
  return (Number(h.readBigUInt64BE(0)) + 0.5) / 2 ** 64;
}

/** Members placement may use: online, approved, reliability >= 0.2, at least one slot, and in the pinned cluster if any. */
export function placeEligible(members: PlaceMember[], pin = ""): PlaceMember[] {
  return members.filter((m) => m.online && m.approved && m.reliability >= PLACE_MIN_REL && m.slots >= 1 && (pin === "" || m.cluster === pin));
}

/** Eligible members ordered by score = -ln(u) / (slots x reliability), smallest first, ties by member id. */
export function placeOrder(project: string, eligible: PlaceMember[]): PlaceScored[] {
  return eligible.map((m) => { const power = m.slots * m.reliability; return { member_id: m.member_id, power, score: -Math.log(placeU(project, m.member_id)) / power }; })
    .sort((a, b) => (a.score !== b.score ? a.score - b.score : a.member_id < b.member_id ? -1 : a.member_id > b.member_id ? 1 : 0));
}

/**
 * The placement of one project: member ids in preference order ([] when no member is eligible).
 * @param n number of active projects; below 1 counts as 1.
 */
export function place(project: string, members: PlaceMember[], n: number, pin = ""): string[] {
  const e = placeEligible(members, pin);
  if (e.length === 0) return [];
  let total = 0; for (const m of e) total += m.slots * m.reliability; // same summing order as Go (input order)
  const share = total / Math.max(1, Math.floor(n) || 1);
  const order = placeOrder(project, e);
  const kmin = Math.min(PLACE_K_MIN, order.length), kmax = Math.min(PLACE_K_MAX, order.length);
  let got = 0, power = 0;
  while (got < kmax && (got < kmin || power < share)) { power += order[got].power; got++; }
  return order.slice(0, got).map((s) => s.member_id);
}
