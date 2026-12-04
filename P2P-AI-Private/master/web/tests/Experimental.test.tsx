// File: decentralized/web/tests/Experimental.test.tsx
// Purpose: UI tests of the Experimental tab: off by default, the owner toggle, starting a mission, proposals rendered as text
//   (an XSS attempt in a proposal stays text and a source link is not clickable), triage calls, and the viewer's read-only view.
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { App } from "../src/App";

const json = (b: unknown, s = 200) => new Response(JSON.stringify(b), { status: s, headers: { "Content-Type": "application/json" } });
const PID = "prj-0123456789abcdef";
function gateway(o: { role?: string; available?: boolean; on?: boolean; mission?: boolean } = {}) {
  const calls: { m: string; url: string; body?: unknown }[] = [];
  let on = o.on ?? false;
  const f = (async (url: string, init?: RequestInit) => {
    const m = init?.method ?? "GET"; calls.push({ m, url, body: init?.body ? JSON.parse(String(init.body)) : undefined });
    if (url === "/v1/models") return json({ data: [{ id: "llama3.2:1b" }] });
    if (url === "/v1/admin/keys") return json({ error: { message: "admin key required", code: "forbidden" } }, 403);
    if (url === "/v1/experimental") return json({ auto_improve: { available: o.available ?? true }, autopilot: { available: false }, disabled: false, tokens_today: 5 });
    if (url === "/v1/projects") return json({ data: [{ id: PID, name: "Demo", instructions: "", role: o.role ?? "owner", files: 0, bytes: 0, notes: 0, version: 1 }] });
    if (url === "/v1/missions/stats") return json({ missions: { running: 1 }, cycles: 2, tokens: 10, tokens_today: 5, tokens_per_day_cap: 200000, proposals: { new: 1 } });
    if (url === "/v1/missions" && m === "GET") return json({ data: o.mission ? [{ id: "msn_0123456789abcdef", kind: "improve", project_id: PID, state: "running", reason: "", goal: "grow adoption", cycle: 1, max_cycles: 20, tokens: 10, proposals_created: 1, resource_scope: "own", model: "llama3.2:1b" }] : [] });
    if (url === "/v1/missions" && m === "POST") return json({ id: "msn_0123456789abcdef" }, 202);
    if (url.endsWith("/events")) return json({ data: [{ seq: 1, at: 1, type: "state", text: "running: started" }] });
    if (url === `/v1/projects/${PID}/experimental` && m === "GET") return json({ auto_improve: on, autopilot: false, resource_scope: "own" });
    if (url === `/v1/projects/${PID}/experimental` && m === "PUT") { on = JSON.parse(String(init?.body)).auto_improve; return json({ auto_improve: on, autopilot: false, resource_scope: "own" }); }
    if (url === `/v1/projects/${PID}/proposals`) return json({ data: [{ id: "prp_0123456789abcdef", title: "<img src=x onerror=alert(1)> Add CLI", kind: "feature", rationale: "<script>alert(1)</script>", effort: "small", steps: ["write docs"], sources: ["https://example.com/docs"], state: "new" }] });
    if (url.includes("/proposals/") && m === "POST") return json({ id: "prp_0123456789abcdef", state: "accepted" });
    return json({ error: { message: "nope" } }, 404);
  }) as unknown as typeof fetch;
  return { f, calls };
}
async function open(g: ReturnType<typeof gateway>) {
  render(<App fetcher={g.f} />);
  fireEvent.change(screen.getByLabelText(/api key/i), { target: { value: "user-key-1234567890" } }); fireEvent.click(screen.getByRole("button", { name: /sign in/i }));
  fireEvent.click(await screen.findByRole("button", { name: "Experimental" }));
  await screen.findByText(/Auto Improve asks a model/);
}
const pick = async () => { const sel = await screen.findByLabelText("Project"); await screen.findByRole("option", { name: "Demo (owner)" }).catch(() => undefined); fireEvent.change(sel, { target: { value: PID } }); };

beforeEach(() => { sessionStorage.clear(); localStorage.clear(); });
afterEach(cleanup);

describe("Experimental tab", () => {
  it("is off by default, and says so when the gateway does not offer it", async () => {
    const g = gateway({ available: false }); await open(g);
    await screen.findByText("Auto Improve is not enabled on this gateway.");
    await pick(); const box = await screen.findByRole("checkbox"); expect((box as HTMLInputElement).disabled).toBe(true); expect((box as HTMLInputElement).checked).toBe(false);
    // the mission routes (503 while the feature is off) are never called
    expect(g.calls.some((c) => c.url.startsWith("/v1/missions"))).toBe(false);
  });
  it("lets the owner switch it on, then start a mission", async () => {
    const g = gateway(); await open(g); await pick();
    fireEvent.click(await screen.findByRole("checkbox"));
    await waitFor(() => expect(g.calls.some((c) => c.m === "PUT" && (c.body as { auto_improve: boolean }).auto_improve === true)).toBe(true));
    fireEvent.change(await screen.findByLabelText("Goal"), { target: { value: "find integrations" } });
    fireEvent.change(screen.getByLabelText("Model"), { target: { value: "llama3.2:1b" } });
    fireEvent.click(screen.getByRole("button", { name: "Start Auto Improve" }));
    await waitFor(() => expect(g.calls.find((c) => c.m === "POST" && c.url === "/v1/missions")?.body).toEqual({ project_id: PID, kind: "improve", goal: "find integrations", model: "llama3.2:1b" }));
  });
  it("shows proposals as text only, sources are not links, and triage calls the gateway", async () => {
    const g = gateway({ on: true, mission: true }); await open(g); await pick();
    await screen.findByText(/Add CLI/);
    expect(document.querySelector("img[src='x']")).toBeNull(); expect(document.querySelector("script")).toBeNull(); expect(document.querySelector("a[href='https://example.com/docs']")).toBeNull();
    screen.getByText(/https:\/\/example.com\/docs/);
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    await waitFor(() => expect(g.calls.some((c) => c.m === "POST" && c.url === `/v1/projects/${PID}/proposals/prp_0123456789abcdef/accept`)).toBe(true));
    fireEvent.click(await screen.findByRole("button", { name: "Status log" }));
    await screen.findByText(/running: started/);
    fireEvent.click(screen.getByRole("button", { name: "Pause" }));
    await waitFor(() => expect(g.calls.some((c) => c.url === "/v1/missions/msn_0123456789abcdef/pause")).toBe(true));
    expect(screen.getByTestId("exp-stats").textContent).toContain("5/200000");
  });
  it("a viewer cannot change the toggle or decide proposals", async () => {
    const g = gateway({ role: "viewer", on: true }); await open(g);
    fireEvent.change(await screen.findByLabelText("Project"), { target: { value: PID } });
    const box = await screen.findByRole("checkbox"); expect((box as HTMLInputElement).disabled).toBe(true);
    await screen.findByText(/Add CLI/); expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
  });
});
