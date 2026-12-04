// File: decentralized/web/tests/More.test.tsx
// Purpose: tests of the P2P-Web pages ported to the decentralized web app: the More tab (getting-started progress, usage,
//   connect-an-app reference without the key) and the admin API keys card (form validation, a new secret shown once and never
//   stored in browser storage, revoke asks first and the root key cannot be revoked, hostile names stay text).
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { App } from "../src/App";
import { startSteps } from "../src/pages/More";
import { keyFormError } from "../src/pages/AdminKeys";

const json = (b: unknown, s = 200) => new Response(JSON.stringify(b), { status: s, headers: { "Content-Type": "application/json" } });
const SECRET = "p2p-secret-0123456789abcdef0123456789abcdef";
function gateway(admin: boolean) {
  const calls: { m: string; url: string; body?: unknown }[] = [];
  const keys = [{ id: "admin-root", name: "root", role: "admin", monthly_cap: null, rps: null, min_trust: "", models: null },
    { id: "k1", name: "<img src=x onerror=alert(1)>", role: "user", monthly_cap: 5000, rps: null, min_trust: "", models: null }];
  const f = (async (url: string, init?: RequestInit) => {
    const m = init?.method ?? "GET"; calls.push({ m, url, body: init?.body ? JSON.parse(String(init.body)) : undefined });
    if (url === "/v1/models") return json({ data: [{ id: "llama3.2:1b" }] });
    if (url === "/v1/projects") return json({ data: [] });
    if (url === "/v1/usage") return json({ key_id: "k1", name: "alice", role: "user", period: "2026-11", prompt_tokens: 1000, completion_tokens: 234, total_tokens: 1234, requests: 3, monthly_cap: 5000, remaining: 3766 });
    if (!admin && url.startsWith("/v1/admin/")) return json({ error: { message: "admin key required", code: "forbidden" } }, 403);
    if (url === "/v1/admin/keys" && m === "GET") return json({ keys });
    if (url === "/v1/admin/keys" && m === "POST") return json({ id: "k2", name: "bob", role: "user", monthly_cap: 100, rps: null, min_trust: "", models: null, key: SECRET }, 201);
    if (url === "/v1/admin/keys/k1" && m === "DELETE") return json({ deleted: true });
    if (url === "/v1/admin/usage") return json({ usage: [{ key_id: "k1", name: "x", role: "user", period: "2026-11", prompt_tokens: 1, completion_tokens: 1, total_tokens: 1234, requests: 3, monthly_cap: 5000, remaining: 3766 }] });
    if (url === "/v1/admin/audit") return json({ events: [{ at: 1_800_000_000, kind: "denied", method: "POST", path: "/v1/admin/keys", key_id: "k1", ip: "", status: 403 }] });
    if (url === "/v1/admin/recommendations") return json({ data: [], note: "" });
    if (url === "/v1/admin/overview") return json({ gateway: { id: null, discovery: false, projects: true, uptime_s: 1 }, own: { nodes_total: 0, nodes_online: 0, inflight: 0, nodes: [] }, peers: { enabled: false, last_refresh_unix: 0, errors: {}, list: [] } });
    return json({ error: { message: "nope" } }, 404);
  }) as unknown as typeof fetch;
  return { f, calls };
}
const signIn = async (g: ReturnType<typeof gateway>, key: string) => {
  render(<App fetcher={g.f} />);
  fireEvent.change(screen.getByLabelText(/api key/i), { target: { value: key } }); fireEvent.click(screen.getByRole("button", { name: /sign in/i }));
};

beforeEach(() => { sessionStorage.clear(); localStorage.clear(); });
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("startSteps", () => {
  it("marks steps from the facts, unknown while a fact is missing, and adds admin steps only for admins", () => {
    const u = startSteps({ admin: false });
    expect(u.map((s) => s.done)).toEqual([true, undefined, undefined, undefined]);
    const a = startSteps({ admin: true, tokens: 10, projects: 0, nodes: 1, keys: 1 });
    expect(a.map((s) => s.done)).toEqual([true, true, false, undefined, true, false]);
    expect(startSteps({ admin: true, keys: 2 })[5].done).toBe(true);
  });
});

describe("keyFormError", () => {
  it("accepts a name with an empty or whole-number cap and refuses the rest", () => {
    expect(keyFormError("alice", "")).toBe(""); expect(keyFormError("alice", "0")).toBe(""); expect(keyFormError("alice", "1000000000000")).toBe("");
    for (const [n, c] of [["", ""], ["  ", ""], ["x".repeat(65), ""], ["a", "-1"], ["a", "1.5"], ["a", "1e3"], ["a", "1000000000001"], ["a", "abc"]])
      expect(keyFormError(n, c)).not.toBe("");
  });
});

describe("More tab", () => {
  it("shows progress, this key's usage and the connect reference without the key", async () => {
    const g = gateway(false); await signIn(g, "user-key-1234567890");
    fireEvent.click(await screen.findByRole("button", { name: "More" }));
    await screen.findByText(/✓ Send a first chat message/);
    expect(screen.queryByText(/Attach a node so/)).toBeNull(); // admin steps only for admins
    fireEvent.click(screen.getByRole("tab", { name: "Usage" }));
    await screen.findByText("1,234 tokens this month (2026-11)"); screen.getByText("Monthly cap 5,000; 3,766 left.");
    fireEvent.click(screen.getByRole("tab", { name: "Connect an app" }));
    expect((await screen.findAllByText(/\/v1\/chat\/completions/, { selector: "code" })).length).toBe(2);
    // SECURITY: the signed-in key never appears in the examples (CWE-200)
    expect(document.body.textContent).not.toContain("user-key-1234567890");
    expect(g.calls.some((c) => c.url.startsWith("/v1/admin/") && c.url !== "/v1/admin/keys")).toBe(false);
  });
});

describe("Admin API keys", () => {
  it("creates a key, shows the secret once, never stores it, and clears it on Done", async () => {
    const g = gateway(true); await signIn(g, "admin-key-1234567890abc");
    fireEvent.click(await screen.findByRole("button", { name: "Admin" }));
    await screen.findByText("API keys");
    // SECURITY: a hostile key name is shown as text (CWE-79)
    await screen.findByText("<img src=x onerror=alert(1)>"); expect(document.querySelector("img")).toBeNull();
    screen.getByText("1,234 tokens, 3 requests this month"); screen.getByText("refused (403)");
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "bob" } });
    fireEvent.change(screen.getByLabelText(/Monthly token cap/), { target: { value: "1.5" } });
    fireEvent.click(screen.getByRole("button", { name: "Create key" }));
    await screen.findByText(/whole number of tokens/);
    expect(g.calls.some((c) => c.m === "POST" && c.url === "/v1/admin/keys")).toBe(false);
    fireEvent.change(screen.getByLabelText(/Monthly token cap/), { target: { value: "100" } });
    fireEvent.click(screen.getByRole("button", { name: "Create key" }));
    await screen.findByText(SECRET);
    expect(g.calls.find((c) => c.m === "POST" && c.url === "/v1/admin/keys")?.body).toEqual({ name: "bob", role: "user", monthly_token_cap: 100 });
    const stored = JSON.stringify({ ...sessionStorage }) + JSON.stringify({ ...localStorage });
    expect(stored).not.toContain(SECRET);
    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByText(SECRET)).toBeNull());
  });
  it("asks before revoking, offers no revoke for the root key, and calls DELETE only after yes", async () => {
    const g = gateway(true); await signIn(g, "admin-key-1234567890abc");
    fireEvent.click(await screen.findByRole("button", { name: "Admin" }));
    await screen.findByText("<img src=x onerror=alert(1)>");
    const revokes = screen.getAllByRole("button", { name: "Revoke" }); expect(revokes).toHaveLength(1); // root has none
    const confirm = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
    fireEvent.click(revokes[0]); expect(g.calls.some((c) => c.m === "DELETE")).toBe(false);
    fireEvent.click(revokes[0]);
    await waitFor(() => expect(g.calls.some((c) => c.m === "DELETE" && c.url === "/v1/admin/keys/k1")).toBe(true));
    expect(confirm).toHaveBeenCalledTimes(2);
  });
});
