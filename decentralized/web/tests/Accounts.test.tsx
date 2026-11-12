// File: decentralized/web/tests/Accounts.test.tsx
// Purpose: UI tests of accounts in the web app: email sign-in (the password is never stored, only the session token),
//   the authenticator-code step, sign-up only when open, sign-out ends the session on the gateway, the Account page
//   (password rules, two-step set-up) and the operator's Accounts card (one-time password shown once, hostile text stays text).
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { App } from "../src/App";
import { newPasswordError } from "../src/pages/Account";

const json = (b: unknown, s = 200) => new Response(JSON.stringify(b), { status: s, headers: { "Content-Type": "application/json" } });
const PW = "correct horse battery"; const TOKEN = "dgs_" + "a".repeat(43); const OTP = "One-Time-Pass-123456";
const ME = { id: "acct_0123456789abcdef", email: "alice@example.org", name: "Alice", created: 1_800_000_000, last_login: 0, disabled: false, totp: false, key_id: "k1" };
function gateway(o: { signup?: "open" | "closed"; accounts?: boolean; totp?: boolean; admin?: boolean } = {}) {
  const calls: { m: string; url: string; body?: any; auth?: string }[] = [];
  const f = (async (url: string, init?: RequestInit) => {
    const m = init?.method ?? "GET"; const auth = (init?.headers as Record<string, string> | undefined)?.Authorization;
    const body = init?.body ? JSON.parse(String(init.body)) : undefined; calls.push({ m, url, body, auth });
    if (url === "/v1/accounts/config") return o.accounts === false ? json({ error: { message: "not found" } }, 404) : json({ enabled: true, signup: o.signup ?? "closed" });
    if (url === "/v1/accounts/register") return json({ account: ME }, 201);
    if (url === "/v1/accounts/login") {
      if (body.password !== PW) return json({ error: { message: "wrong email or password", code: "invalid_credentials" } }, 401);
      if (o.totp && !body.code) return json({ error: { message: "enter the code from your authenticator app", code: "totp_required" } }, 401);
      return json({ token: TOKEN, expires_in: 43200, account: ME });
    }
    if (url === "/v1/accounts/me") return json({ account: ME, signup: "closed" });
    if (url === "/v1/accounts/logout") return json({ signed_out: true });
    if (url === "/v1/accounts/password") return json({ changed: true });
    if (url === "/v1/accounts/totp/setup") return json({ secret: "JBSWY3DPEHPK3PXP", otpauth_url: "otpauth://totp/x" });
    if (url === "/v1/models") return json({ data: [{ id: "llama3.2:1b" }] });
    if (url === "/v1/projects") return json({ data: [] });
    if (url === "/v1/usage") return json({ key_id: "k1", name: "a", role: "user", period: "2026-11", prompt_tokens: 0, completion_tokens: 0, total_tokens: 0, requests: 0, monthly_cap: 200000, remaining: 200000 });
    if (url.startsWith("/v1/admin/") && !o.admin) return json({ error: { message: "admin key required", code: "forbidden" } }, 403);
    if (url === "/v1/admin/accounts" && m === "GET") return json({ accounts: [{ ...ME, name: "<img src=x onerror=alert(1)>" }], signup: "closed", max: 1000 });
    if (url === "/v1/admin/accounts" && m === "POST") return json({ account: { ...ME, id: "acct_fedcba9876543210", email: body.email }, password: OTP }, 201);
    if (url === "/v1/admin/keys") return json({ keys: [] });
    if (url === "/v1/admin/usage") return json({ usage: [] });
    if (url === "/v1/admin/audit") return json({ events: [] });
    if (url === "/v1/admin/recommendations") return json({ data: [], note: "" });
    if (url === "/v1/admin/overview") return json({ gateway: { id: null, discovery: false, projects: true, uptime_s: 1 }, own: { nodes_total: 0, nodes_online: 0, inflight: 0, nodes: [] }, peers: { enabled: false, last_refresh_unix: 0, errors: {}, list: [] } });
    return json({ error: { message: "nope" } }, 404);
  }) as unknown as typeof fetch;
  return { f, calls };
}
const storage = () => JSON.stringify({ ...sessionStorage }) + JSON.stringify({ ...localStorage });

beforeEach(() => { sessionStorage.clear(); localStorage.clear(); });
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("newPasswordError", () => {
  it("checks length and that both entries match", () => {
    expect(newPasswordError("short", "short")).toMatch(/10/);
    expect(newPasswordError("x".repeat(129), "x".repeat(129))).toMatch(/128/);
    expect(newPasswordError(PW, PW + "!")).toMatch(/not the same/);
    expect(newPasswordError(PW, PW)).toBe("");
  });
});

describe("email sign-in", () => {
  it("signs in with email and password, stores only the session token, and signing out ends the session", async () => {
    const g = gateway(); render(<App fetcher={g.f} />);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "alice@example.org" } });
    expect(screen.queryByRole("tab", { name: "Create account" })).toBeNull(); // sign-up closed
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "wrong password!" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await screen.findByText("wrong email or password");
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: PW } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await screen.findByRole("button", { name: "Projects" });
    // SECURITY: the password is never stored, only the session token (CWE-922)
    expect(storage()).not.toContain(PW); expect(sessionStorage.getItem("p2p.key")).toBe(TOKEN); expect(localStorage.getItem("p2p.key")).toBeNull();
    expect(g.calls.filter((c) => c.url === "/v1/accounts/login").pop()?.body).toEqual({ email: "alice@example.org", password: PW });
    expect(g.calls.every((c) => !c.url.includes(PW))).toBe(true); // never in a URL (CWE-598)
    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(g.calls.some((c) => c.url === "/v1/accounts/logout" && c.auth === "Bearer " + TOKEN)).toBe(true));
    expect(sessionStorage.getItem("p2p.key")).toBeNull();
  });
  it("asks for the authenticator code when the account has two-step sign-in", async () => {
    const g = gateway({ totp: true }); render(<App fetcher={g.f} />);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "alice@example.org" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: PW } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    fireEvent.change(await screen.findByLabelText("Authenticator code"), { target: { value: "123456" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await screen.findByRole("button", { name: "Projects" });
    expect(g.calls.filter((c) => c.url === "/v1/accounts/login").pop()?.body).toEqual({ email: "alice@example.org", password: PW, code: "123456" });
  });
  it("offers sign-up when open, then signs the new account in", async () => {
    const g = gateway({ signup: "open" }); render(<App fetcher={g.f} />);
    fireEvent.click(await screen.findByRole("tab", { name: "Create account" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Alice" } });
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "alice@example.org" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: PW } });
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));
    await screen.findByRole("button", { name: "Projects" });
    expect(g.calls.find((c) => c.url === "/v1/accounts/register")?.body).toEqual({ email: "alice@example.org", password: PW, name: "Alice" });
  });
  it("shows only the API key form when the gateway has no accounts", async () => {
    const g = gateway({ accounts: false }); render(<App fetcher={g.f} />);
    await waitFor(() => expect(g.calls.some((c) => c.url === "/v1/accounts/config")).toBe(true));
    expect(screen.getByLabelText(/api key/i)).toBeTruthy(); expect(screen.queryByRole("tab", { name: "Email" })).toBeNull();
  });
});

describe("Account page and operator accounts", () => {
  it("More > Account checks the new password locally, then changes it; two-step set-up shows the key to type", async () => {
    sessionStorage.setItem("p2p.key", TOKEN);
    const g = gateway(); render(<App fetcher={g.f} />);
    fireEvent.click(await screen.findByRole("button", { name: "More" }));
    fireEvent.click(screen.getByRole("tab", { name: "Account" }));
    await screen.findByText("alice@example.org");
    fireEvent.change(screen.getByLabelText("Current password"), { target: { value: PW } });
    fireEvent.change(screen.getByLabelText(/^New password \(/), { target: { value: "another good password" } });
    fireEvent.change(screen.getByLabelText("New password again"), { target: { value: "another good passwordX" } });
    fireEvent.click(screen.getByRole("button", { name: "Change password" }));
    await screen.findByText("The two new passwords are not the same.");
    expect(g.calls.some((c) => c.url === "/v1/accounts/password")).toBe(false);
    fireEvent.change(screen.getByLabelText("New password again"), { target: { value: "another good password" } });
    fireEvent.click(screen.getByRole("button", { name: "Change password" }));
    await screen.findByText(/Password changed/);
    fireEvent.click(screen.getByRole("button", { name: "Set up" }));
    await screen.findByText("JBSWY3DPEHPK3PXP");
    expect(storage()).not.toContain("JBSWY3DPEHPK3PXP"); expect(storage()).not.toContain("another good password");
  });
  it("the operator creates an account; the one-time password is shown once and never stored; names stay text", async () => {
    sessionStorage.setItem("p2p.key", "admin-key-1234567890abc");
    const g = gateway({ admin: true }); render(<App fetcher={g.f} />);
    fireEvent.click(await screen.findByRole("button", { name: "Admin" }));
    await screen.findByText("Accounts");
    expect(document.querySelector("img")).toBeNull(); await screen.findByText(/<img src=x onerror=alert\(1\)>/);
    const form = screen.getByRole("button", { name: "Create account" }).closest("form")!;
    fireEvent.change(form.querySelector("input[type=email]")!, { target: { value: "bob@example.org" } });
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));
    await screen.findByText(OTP); expect(storage()).not.toContain(OTP);
    fireEvent.click(screen.getAllByRole("button", { name: "Done" })[0]);
    await waitFor(() => expect(screen.queryByText(OTP)).toBeNull());
  });
});
