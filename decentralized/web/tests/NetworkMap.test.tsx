// File: decentralized/web/tests/NetworkMap.test.tsx
// Purpose: tests of the Federation Hub network map: the tree from the hub down to nodes (this gateway placed under its own
//   member entry, members tagged pending/offline/unreliable, discovery peers as a second tree), the fallbacks without a hub
//   view, and that hostile labels from other operators render as text only.
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { networkTree, NetworkMap } from "../src/pages/NetworkMap";
import type { HubInfo, Overview } from "../src/api";

const NOW = 1_800_000_000;
const overview = (extra: Partial<Overview> = {}): Overview => ({
  gateway: { id: "f".repeat(40), discovery: true, projects: true, uptime_s: 60 },
  own: { nodes_total: 2, nodes_online: 1, inflight: 1, nodes: [
    { id: "n1", name: "gpu-box", kind: "gpu", tier: "mid", trust: "private", online: true, models: 2, inflight: 1, failures: 0 },
    { id: "n2", name: "laptop", kind: "cpu", tier: "edge", trust: "public", online: false, models: 1, inflight: 0, failures: 0 }] },
  peers: { enabled: true, last_refresh_unix: NOW, errors: {}, list: [
    { gateway_id: "d".repeat(40), region: "eu", enrollment: "closed", offers_public: false, models: ["a"], nodes: { private: 1, trusted: 0, public: 2 }, median_ms: 40, probe_ok: 5, probe_fail: 5, first_seen_unix: NOW - 9e5, reliability: 0.5, reliability_recent: 0.5, stale: false }] },
  ...extra,
});
const member = (id: string, o: Partial<NonNullable<HubInfo["members"]>[number]> = {}) => ({ member_id: id, label: "", status: "approved", trust: "trusted", connected: true, last_seen: "", software: "", in_flight: 0, entries: 1,
  models: [{ name: "qwen2.5:3b", nodes: { trusted: 2, public: 1 } }], free_slots: 1, max_concurrent: 2, requests: 10, ok: 10, errors: 0, reliability: 1, ...o });
const SELF = "a".repeat(40);
const hub: HubInfo = { configured: true, ok: true, self_member_id: SELF, hub: { hub_id: "hub-1", members: { pending: 1, approved: 3, revoked: 0 }, connected: 2 },
  members: [member(SELF, { label: "Ours" }), member("b".repeat(40), { label: "Bob's gateway", reliability: 0.5 }), member("c".repeat(40), { status: "pending", trust: "" }), member("e".repeat(40), { connected: false, label: "<img src=x onerror=alert(1)>" })] };

afterEach(cleanup);

describe("networkTree", () => {
  it("puts the hub on top, its members below, this gateway's own nodes under its member entry, and peers as a second tree", () => {
    const [h, peers] = networkTree(overview(), hub);
    expect(h.label).toBe("Federation hub hub-1"); expect(h.detail).toContain("1 waiting for approval");
    expect(h.children.map((c) => [c.label, c.tag])).toEqual([["Ours (this gateway)", undefined], ["Bob's gateway", "unreliable"], ["cccccccccccc…", "pending"], ["<img src=x onerror=alert(1)>", "offline"]]);
    expect(h.children[0].children.map((n) => [n.label, n.tag])).toEqual([["gpu-box", undefined], ["laptop", "offline"]]);
    expect(h.children[0].detail).toContain("nodes 2 trusted, 1 public (self-reported)");
    expect(peers.label).toBe("Other gateways (discovery)"); expect(peers.children[0].tag).toBe("unreliable"); expect(peers.children[0].detail).toContain("nodes 3");
  });
  it("adds this gateway under the hub when it is not a member, and falls back without a hub view", () => {
    const [h] = networkTree(overview(), { ...hub, self_member_id: null });
    expect(h.children.at(-1)?.label).toBe("This gateway");
    const fed = networkTree(overview({ federation: { enabled: true, state: "connected", member_id: SELF, hub_id: "9".repeat(64) } }), { configured: false });
    expect(fed[0].label).toBe("Federation hub 999999999999…"); expect(fed[0].children[0].label).toBe("This gateway");
    const solo = networkTree(overview({ peers: { enabled: false, last_refresh_unix: 0, errors: {}, list: [] } }), null);
    expect(solo).toHaveLength(1); expect(solo[0].label).toBe("This gateway"); expect(solo[0].children).toHaveLength(2);
  });
});

describe("NetworkMap", () => {
  it("renders labels from other operators as text and explains how to see every member", () => {
    render(<NetworkMap o={overview()} hub={hub} />);
    screen.getByText("<img src=x onerror=alert(1)>"); expect(document.querySelector("img")).toBeNull();
    cleanup(); render(<NetworkMap o={overview()} hub={{ configured: false }} />);
    screen.getByText(/DGW_HUB_ADMIN_URL/);
    cleanup(); render(<NetworkMap o={overview()} hub={{ configured: true, ok: false, error: "the hub refused the key" }} />);
    screen.getByText("Hub not readable: the hub refused the key");
  });
});
