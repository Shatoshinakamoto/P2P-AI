// File: decentralized/web/tests/HubClusters.test.tsx
// Purpose: tests of gateway clusters on the Federation Hub page: the network map groups members under their clusters, the
//   Clusters card is read-only without the hub admin key, and with it sends only checked changes through the gateway (never
//   to the hub directly), shows the hub's refusal as text, and confirms before deleting.
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { networkTree } from "../src/pages/NetworkMap";
import { HubClusters, clusterFormError } from "../src/pages/HubClusters";
import { Api, type HubInfo, type Overview } from "../src/api";

const o: Overview = { gateway: { id: "f".repeat(40), discovery: false, projects: true, uptime_s: 1 }, own: { nodes_total: 0, nodes_online: 0, inflight: 0, nodes: [] }, peers: { enabled: false, last_refresh_unix: 0, errors: {}, list: [] } };
const m = (id: string, cluster: string, label: string, kind = "go") => ({ member_id: id, label, status: "approved", trust: "trusted", connected: true, last_seen: "", software: "", kind, cluster, gateways: 1, depth: 0,
  in_flight: 0, entries: 1, models: [], free_slots: 1, max_concurrent: 1, requests: 0, ok: 0, errors: 0, reliability: 0.9 });
const A = "a".repeat(40), B = "b".repeat(40), C = "c".repeat(40);
const hub = (can: boolean): HubInfo => ({ configured: true, ok: true, self_member_id: A, can_edit_clusters: can, hub: { hub_id: "hub-1", members: { pending: 0, approved: 3, revoked: 0 }, connected: 3 },
  clusters: [{ name: "volunteers", label: "Volunteers", members: [B], open: true, created_at: 1 }, { name: "eu", label: "", members: [A], open: false, created_at: 2 }],
  members: [m(A, "eu", "Ours", "decentralized"), m(B, "volunteers", "<b>Bob</b>"), m(C, "", "Carol")] });

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("clusters on the network map", () => {
  it("puts members under their clusters, members in none directly under the hub", () => {
    const [h] = networkTree(o, hub(false));
    expect(h.children.map((c) => [c.label, c.tag])).toEqual([["Volunteers", "cluster"], ["eu", "cluster"], ["Carol", undefined]]);
    expect(h.children[0].detail).toContain("open joining lands here");
    expect(h.children[1].children.map((c) => c.label)).toEqual(["Ours (this gateway)"]);
    expect(h.children[1].children[0].detail).toContain("decentralized gateway");
    expect(networkTree(o, { ...hub(false), clusters: [] })[0].children).toHaveLength(3);
  });
});

describe("Clusters card", () => {
  it("checks names like the hub", () => {
    expect(clusterFormError("eu-west", "")).toBe(""); expect(clusterFormError("EU", "")).toMatch(/lowercase/);
    expect(clusterFormError("-x", "")).toMatch(/lowercase/); expect(clusterFormError("x", "y".repeat(65))).toMatch(/64/);
  });
  it("is read-only without the hub admin key and renders labels as text", () => {
    render(<HubClusters api={new Api("k", vi.fn() as any)} hub={hub(false)} onChanged={() => {}} />);
    screen.getByText(/DGW_HUB_ADMIN_KEY_FILE/); expect(screen.queryByRole("button", { name: "Create cluster" })).toBeNull();
    screen.getByText("<b>Bob</b>"); expect(document.querySelector("b")).toBeNull();
    cleanup(); render(<HubClusters api={new Api("k", vi.fn() as any)} hub={{ ...hub(false), clusters: null }} onChanged={() => {}} />);
    screen.getByText(/no gateway clusters yet/);
  });
  it("with the admin key: creates, moves and deletes through the gateway only, and shows the hub's refusal", async () => {
    const calls: { m: string; url: string; body?: string }[] = [];
    const f = vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ m: init?.method ?? "GET", url, body: init?.body as string | undefined });
      if (init?.method === "DELETE") return new Response(JSON.stringify({ error: { message: "the cluster still has members; move them first", code: "conflict" } }), { status: 409, headers: { "Content-Type": "application/json" } });
      return new Response(JSON.stringify({ changed: true }), { status: 200, headers: { "Content-Type": "application/json" } });
    });
    const changed = vi.fn(); vi.spyOn(window, "confirm").mockReturnValue(true);
    render(<HubClusters api={new Api("k", f as any)} hub={hub(true)} onChanged={changed} />);
    fireEvent.change(screen.getByLabelText("Name (a-z, 0-9, -)"), { target: { value: "Bad Name" } });
    fireEvent.click(screen.getByRole("button", { name: "Create cluster" }));
    await screen.findByText(/lowercase/); expect(calls).toHaveLength(0);
    fireEvent.change(screen.getByLabelText("Name (a-z, 0-9, -)"), { target: { value: "us-east" } });
    fireEvent.change(screen.getByLabelText("Label (optional)"), { target: { value: "US East" } });
    fireEvent.click(screen.getByRole("button", { name: "Create cluster" }));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(1));
    expect(calls[0]).toEqual({ m: "POST", url: "/v1/admin/hub/clusters", body: JSON.stringify({ name: "us-east", label: "US East" }) });
    fireEvent.change(screen.getByLabelText("Carol"), { target: { value: "eu" } });
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(2));
    expect(calls[1]).toEqual({ m: "POST", url: "/v1/admin/hub/members/cluster", body: JSON.stringify({ member_id: C, cluster: "eu" }) });
    fireEvent.click(screen.getAllByRole("button", { name: "Delete" })[0]);
    await screen.findByText("the cluster still has members; move them first");
    expect(calls[2]).toMatchObject({ m: "DELETE", url: "/v1/admin/hub/clusters/volunteers" });
    expect(calls.every((c) => c.url.startsWith("/v1/admin/hub/"))).toBe(true);
  });
});

describe("Project pins", () => {
  it("lists projects when the pool is on and pins one through the gateway", async () => {
    const calls: { m: string; url: string; body?: string }[] = [];
    const f = vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ m: init?.method ?? "GET", url, body: init?.body as string | undefined });
      const j = url === "/v1/projects" ? { data: [{ id: "prj-0123456789abcdef", name: "<b>Plans</b>", instructions: "", role: "owner", files: 0, bytes: 0, notes: 0, version: 1, cluster: "" }] } : { id: "prj-0123456789abcdef", cluster: "eu" };
      return new Response(JSON.stringify(j), { status: 200, headers: { "Content-Type": "application/json" } });
    });
    render(<HubClusters api={new Api("k", f as any)} hub={{ ...hub(false), pool: "always" }} onChanged={() => {}} />);
    const sel = await screen.findByLabelText("<b>Plans</b>"); expect(document.querySelector("b")).toBeNull();
    fireEvent.change(sel, { target: { value: "eu" } });
    await waitFor(() => expect(calls.some((c) => c.m === "PUT")).toBe(true));
    expect(calls.find((c) => c.m === "PUT")).toEqual({ m: "PUT", url: "/v1/admin/hub/projects/prj-0123456789abcdef/cluster", body: JSON.stringify({ cluster: "eu" }) });
    await waitFor(() => expect((screen.getByLabelText("<b>Plans</b>") as HTMLSelectElement).value).toBe("eu"));
    cleanup(); calls.length = 0;
    render(<HubClusters api={new Api("k", f as any)} hub={{ ...hub(false), pool: "off" }} onChanged={() => {}} />);
    expect(screen.queryByText("Project pins")).toBeNull(); expect(calls).toHaveLength(0);
  });
});
