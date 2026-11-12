// File: decentralized/web/tests/HubPlacement.test.tsx
// Purpose: tests of the Project placement card: the hub's counts per member gateway, the fallback for an older hub, and the
//   "what if" form (checked locally, then asked from the gateway; labels from other operators stay text).
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { HubPlacement, whatIfError } from "../src/pages/HubPlacement";
import { Api, type HubInfo } from "../src/api";

const A = "a".repeat(40), B = "b".repeat(40);
const row = (id: string, o = {}) => ({ member_id: id, cluster: "", kind: "go", gateways: 1, slots: 8, reliability: 1, eligible: true, power: 8, projects: 2, ...o });
const hub: HubInfo = { configured: true, ok: true, hub: { hub_id: "h", members: { pending: 0, approved: 2, revoked: 0 }, connected: 2 },
  members: [{ member_id: A, label: "<i>Alice</i>" } as any],
  placement: { projects: 2, gateways_total: 2, power_total: 12, share: 6, gateways_per_project: 2, sampled: false, members: [row(A, { cluster: "eu" }), row(B, { eligible: false, slots: 0, power: 0, projects: 0 })] } };

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("Project placement", () => {
  it("checks the what-if number", () => { expect(whatIfError("10")).toBe(""); for (const b of ["0", "2001", "1.5", "x", ""]) expect(whatIfError(b)).toMatch(/1 to 2000/); });
  it("shows the hub's placement per gateway, labels as text, and the older-hub fallback", () => {
    render(<HubPlacement api={new Api("k", vi.fn() as any)} hub={hub} />);
    screen.getByText("2 active projects over 2 gateways"); screen.getByText("<i>Alice</i>"); expect(document.querySelector("i")).toBeNull();
    screen.getByText(/bbbbbbbbbbbb… \(not eligible\)/); screen.getByText("eu"); screen.getByText(/DGW_HUB_POOL=off/);
    cleanup(); render(<HubPlacement api={new Api("k", vi.fn() as any)} hub={{ ...hub, pool: "fallback" }} />); screen.getByText(/when no node of this gateway/);
    cleanup(); render(<HubPlacement api={new Api("k", vi.fn() as any)} hub={{ ...hub, placement: null }} />);
    screen.getByText(/does not report project placement yet/);
  });
  it("asks the gateway for a what-if only with a valid number", async () => {
    const f = vi.fn(async () => new Response(JSON.stringify({ projects: 12, power_total: 12, share: 1, gateways_per_project: 2, members: [{ member_id: A, projects: 12, power: 8 }], note: "Advice only" }), { status: 200, headers: { "Content-Type": "application/json" } }));
    render(<HubPlacement api={new Api("k", f as any)} hub={hub} />);
    fireEvent.change(screen.getByLabelText("Number of projects"), { target: { value: "5000" } }); fireEvent.click(screen.getByRole("button", { name: "Show" }));
    await screen.findByText(/1 to 2000/); expect(f).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText("Number of projects"), { target: { value: "12" } }); fireEvent.click(screen.getByRole("button", { name: "Show" }));
    await screen.findByText(/12 projects · share per project 1/);
    expect((f.mock.calls[0] as any)[0]).toBe("/v1/admin/hub/what-if?projects=12");
  });
});
