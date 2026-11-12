// File: decentralized/web/tests/App.test.tsx
// Purpose: UI tests: sign-in flow, key storage and sign-out, chat streaming rendered as text (an XSS attempt stays text),
//   draft kept after a failed send, tabs by role, rejected key.
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { App } from "../src/App";
import { peerLabel } from "../src/pages/Admin";

const json = (b: unknown, s = 200) => new Response(JSON.stringify(b), { status: s, headers: { "Content-Type": "application/json" } });
function gateway(opts: { admin?: boolean; reply?: string; chatStatus?: number; federation?: unknown } = {}) {
  const calls: string[] = [];
  const f = (async (url: string, init?: RequestInit) => {
    calls.push(`${init?.method ?? "GET"} ${url}`);
    if (url === "/v1/models") return json({ data: [{ id: "llama3.2:1b" }] });
    if (url === "/v1/projects") return json({ data: [] });
    if (url === "/v1/admin/keys") return opts.admin ? json({ keys: [] }) : json({ error: { message: "admin key required", code: "forbidden" } }, 403);
    if (url === "/v1/admin/recommendations") return json({ data: [{ id: "rec-aaaaaaaaaaaa", rule: "single_provider", severity: "info", title: "Only one node serves qwen", why: "gpu-box is the only provider", steps: ["ollama pull qwen"], status: "open" }], note: "advice" });
    if (url === "/v1/admin/recommendations/rec-aaaaaaaaaaaa/approve") return json({ id: "rec-aaaaaaaaaaaa", rule: "single_provider", severity: "info", title: "Only one node serves qwen", why: "gpu-box is the only provider", steps: ["ollama pull qwen"], status: "approved" });
    if (url === "/v1/admin/overview") return json({ gateway: { id: null, discovery: false, projects: true, uptime_s: 120 }, own: { nodes_total: 1, nodes_online: 1, inflight: 0, nodes: [{ id: "n1", name: "gpu-box", kind: "gpu", tier: "mid", trust: "private", online: true, models: 2, inflight: 0, failures: 0 }] }, peers: { enabled: false, last_refresh_unix: 0, errors: {}, list: [] }, ...(opts.federation ? { federation: opts.federation } : {}) });
    if (url === "/v1/chat/completions") {
      if (opts.chatStatus) return json({ error: { message: "rate limit exceeded", code: "rate_limit_exceeded" } }, opts.chatStatus);
      const text = opts.reply ?? "Hello there";
      return new Response(new ReadableStream({ start(c) { c.enqueue(new TextEncoder().encode(`data: ${JSON.stringify({ choices: [{ delta: { content: text } }] })}\n\ndata: [DONE]\n\n`)); c.close(); } }), { status: 200 });
    }
    return json({ error: { message: "nope" } }, 404);
  }) as unknown as typeof fetch;
  return { f, calls };
}
const signIn = async (key = "user-key-1234567890") => { fireEvent.change(screen.getByLabelText(/api key/i), { target: { value: key } }); fireEvent.click(screen.getByRole("button", { name: /sign in/i })); };

beforeEach(() => { sessionStorage.clear(); localStorage.clear(); });
afterEach(cleanup);

describe("peerLabel", () => {
  it("flags a peer that answers badly lately, then a young one, else nothing", () => {
    const now = 1_800_000_000;
    expect(peerLabel({ first_seen_unix: now - 90 * 86400, reliability_recent: 0.5 }, now)).toBe("unreliable");
    expect(peerLabel({ first_seen_unix: now - 3600, reliability_recent: 0.5 }, now)).toBe("unreliable");
    expect(peerLabel({ first_seen_unix: now - 3600, reliability_recent: 1 }, now)).toBe("new");
    expect(peerLabel({ first_seen_unix: now - 3600, reliability_recent: null }, now)).toBe("new");
    expect(peerLabel({ first_seen_unix: now - 2 * 86400, reliability_recent: 0.8 }, now)).toBe("");
    expect(peerLabel({ first_seen_unix: now - 2 * 86400 }, now)).toBe("");
  });
});

describe("App", () => {
  it("shows sign-in first, then Chat and Projects for a normal key (no Admin tab)", async () => {
    const g = gateway(); render(<App fetcher={g.f} />);
    await signIn();
    await screen.findByRole("button", { name: "Projects" });
    expect(screen.queryByRole("button", { name: "Admin" })).toBeNull();
    expect(sessionStorage.getItem("p2p.key")).toBe("user-key-1234567890"); expect(localStorage.getItem("p2p.key")).toBeNull();
  });
  it("shows the Admin tab and the own nodes for an admin key", async () => {
    const g = gateway({ admin: true }); render(<App fetcher={g.f} />); await signIn("admin-key-1234567890abc");
    fireEvent.click(await screen.findByRole("button", { name: "Admin" }));
    expect(await screen.findAllByText("gpu-box")).toHaveLength(2); // in the network map and in Your nodes
    expect(screen.getByText(/Peer discovery is off/)).toBeTruthy();
  });
  it("shows federation state for an admin, hides zero counts and keeps a hostile hub error as text", async () => {
    const fed = { enabled: true, state: "disconnected", member_id: "m1", hub_id: "abcdef0123456789abcdef", last_error: "<img src=x onerror=alert(1)>", running: 0, counts: { accepted: 3, failed: 0, results_not_sent: 1 } };
    const g = gateway({ admin: true, federation: fed }); const { container } = render(<App fetcher={g.f} />); await signIn("admin-key-1234567890abc");
    fireEvent.click(await screen.findByRole("button", { name: "Admin" }));
    await screen.findByText("Disconnected, retrying"); expect(screen.getByText(/hub abcdef012345… · 0 hub requests running · 3 accepted · 1 results not sent/)).toBeTruthy();
    expect(screen.queryByText(/failed/)).toBeNull(); expect(screen.getByText(/Last problem: <img/)).toBeTruthy(); expect(container.querySelector("img")).toBeNull();
  });
  it("lists recommendations as advice and reveals the steps only after approval", async () => {
    const g = gateway({ admin: true }); render(<App fetcher={g.f} />); await signIn("admin-key-1234567890abc");
    fireEvent.click(await screen.findByRole("button", { name: "Admin" }));
    await screen.findByText("Only one node serves qwen"); expect(screen.queryByText("ollama pull qwen")).toBeNull(); expect(screen.getByText(/Nothing changes until you run the steps/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /approve/i }));
    await screen.findByText("ollama pull qwen");
  });
  it("streams an answer and renders hostile markup as plain text", async () => {
    const hostile = '<img src=x onerror="alert(1)"><script>alert(2)</script>';
    const g = gateway({ reply: hostile }); const { container } = render(<App fetcher={g.f} />); await signIn();
    await waitFor(() => expect((screen.getByLabelText("Message") as HTMLTextAreaElement)).toBeTruthy());
    await waitFor(() => expect(screen.getByRole("combobox", { name: /model/i })).toHaveProperty("value", "llama3.2:1b"));
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "hi" } }); fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await screen.findByText(hostile);
    expect(container.querySelector("img")).toBeNull(); expect(container.querySelector("script")).toBeNull();
  });
  it("gives the text back and keeps it as a draft when the send fails", async () => {
    const g = gateway({ chatStatus: 429 }); render(<App fetcher={g.f} />); await signIn();
    await waitFor(() => expect(screen.getByRole("combobox", { name: /model/i })).toHaveProperty("value", "llama3.2:1b"));
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "important question" } }); fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await screen.findByText("rate limit exceeded");
    expect((screen.getByLabelText("Message") as HTMLTextAreaElement).value).toBe("important question"); expect(localStorage.getItem("p2p.draft")).toBe("important question");
  });
  it("remembers the key on the device only when asked, and sign-out clears everything", async () => {
    const g = gateway(); render(<App fetcher={g.f} />);
    fireEvent.click(screen.getByLabelText(/remember/i)); await signIn();
    await screen.findByRole("button", { name: "Projects" });
    expect(localStorage.getItem("p2p.key")).toBe("user-key-1234567890");
    fireEvent.click(screen.getByRole("button", { name: /sign out/i }));
    expect(sessionStorage.getItem("p2p.key")).toBeNull(); expect(localStorage.getItem("p2p.key")).toBeNull(); screen.getByLabelText(/api key/i);
  });
  it("returns to sign-in with a message when the gateway rejects the key", async () => {
    const f = (async () => json({ error: { message: "invalid or missing API key", code: "unauthenticated" } }, 401)) as unknown as typeof fetch;
    render(<App fetcher={f} />); await signIn("wrong-key-1234567890");
    await screen.findByText(/was not accepted/i); expect(sessionStorage.getItem("p2p.key")).toBeNull();
  });
});
