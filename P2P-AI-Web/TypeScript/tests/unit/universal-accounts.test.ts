// Tests for "Sign in with a P2P-AI account" (src/lib/universal-accounts.ts, ADR-030 phase A3) against a small
// in-process fake of the account service (cmd/p2p-accounts) on 127.0.0.1.
// SECURITY focus: settings are allow-listed (https only, loopback http as a dev exception); the state must match the
// browser's cookie and is single use (login CSRF, replay); PKCE S256 is sent and checked by the fake; the profile must
// match the token; a local password user is never taken over by e-mail; refresh tokens are stored sealed and rotated
// with one refresh at a time; a refused refresh ends the person's web sessions, a busy home (429) does not.
// Fixtures use random throwaway tokens only; nothing here is a real credential.
import { createServer, type IncomingMessage, type Server } from "node:http";
import { createHash, randomBytes } from "node:crypto";
import type { AddressInfo } from "node:net";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { get, now, run, uid } from "@/lib/db";
import { hashPassword } from "@/lib/crypto";
import { createSession } from "@/lib/auth";
import { open } from "@/lib/secretbox";
import {
  accountGatewayToken, accountsEnabled, finishLogin, isAccountUser, readAccountsConfig, resetAccountsForTests,
  signOutAccount, startLogin,
} from "@/lib/universal-accounts";

// ---- fake account service: /token (authorization_code + refresh_token with rotation), /v1/me, /revoke
type Grant = { challenge: string; clientId: string; redirect: string };
const fake = {
  codes: new Map<string, Grant>(),
  refresh: new Set<string>(),
  revoked: [] as string[],
  refreshCalls: 0,
  refreshStatus: 200,
  passwordChange: false,
  account: { id: "acct-1", email: "Ada@Example.org", name: "Ada <b>L</b>", disabled: false },
  meId: "" as string, // overrides the /v1/me id when set (profile mismatch case)
  lastResource: "",
};
let server: Server;
let base = "";
const tok = () => randomBytes(24).toString("base64url");

function body(req: IncomingMessage): Promise<URLSearchParams> {
  return new Promise((res) => { let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => res(new URLSearchParams(b))); });
}

beforeAll(async () => {
  server = createServer(async (req, res) => {
    const send = (s: number, j: unknown) => { res.writeHead(s, { "content-type": "application/json" }); res.end(JSON.stringify(j)); };
    if (req.method === "POST" && req.url === "/token") {
      const f = await body(req);
      fake.lastResource = f.get("resource") ?? "";
      if (f.get("grant_type") === "authorization_code") {
        const g = fake.codes.get(f.get("code") ?? "");
        fake.codes.delete(f.get("code") ?? "");
        const challenge = createHash("sha256").update(f.get("code_verifier") ?? "").digest("base64url");
        // Like the real service: the PKCE verifier, client and redirect must match the authorize request.
        if (!g || g.challenge !== challenge || g.clientId !== f.get("client_id") || g.redirect !== f.get("redirect_uri")) return send(400, { error: "invalid_grant" });
        const refresh = tok();
        fake.refresh.add(refresh);
        return send(200, { refresh_token: refresh, access_token: tok(), session_id: "s1", account_id: fake.account.id, audience: base, expires_in: 300, ...(fake.passwordChange ? { password_change_required: true } : {}) });
      }
      if (f.get("grant_type") === "refresh_token") {
        fake.refreshCalls++;
        await new Promise((r) => setTimeout(r, 20)); // lets concurrent callers overlap
        if (fake.refreshStatus !== 200) return send(fake.refreshStatus, { error: "nope" });
        const old = f.get("refresh_token") ?? "";
        if (!fake.refresh.delete(old)) return send(400, { error: "invalid_grant" }); // reuse of a rotated token
        const next = tok();
        fake.refresh.add(next);
        return send(200, { refresh_token: next, access_token: `gw-${tok()}`, expires_in: 300, audience: f.get("resource") });
      }
      return send(400, { error: "unsupported_grant_type" });
    }
    if (req.method === "GET" && req.url === "/v1/me") {
      if (!(req.headers.authorization ?? "").startsWith("Bearer ")) return send(401, {});
      return send(200, { ...fake.account, id: fake.meId || fake.account.id });
    }
    if (req.method === "POST" && req.url === "/revoke") {
      const f = await body(req);
      fake.revoked.push(f.get("token") ?? "");
      fake.refresh.delete(f.get("token") ?? "");
      return send(200, {});
    }
    send(404, {});
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", () => r()));
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});
afterAll(() => new Promise<void>((r) => server.close(() => r())));

function configure() {
  process.env.WEB_DATA_KEY = randomBytes(32).toString("base64");
  process.env.WEB_ACCOUNTS_HOME = base;
  process.env.WEB_ACCOUNTS_CLIENT_ID = "p2p-web";
  process.env.WEB_ACCOUNTS_REDIRECT_URL = "http://127.0.0.1:3000/api/auth/account/callback";
  process.env.WEB_ACCOUNTS_GATEWAY_ID = "gw-test-1";
}

beforeEach(() => {
  configure();
  resetAccountsForTests();
  fake.codes.clear();
  fake.refresh.clear();
  fake.revoked = [];
  fake.refreshCalls = 0;
  fake.refreshStatus = 200;
  fake.passwordChange = false;
  fake.meId = "";
  fake.account = { id: `acct-${randomBytes(4).toString("hex")}`, email: `ada-${randomBytes(4).toString("hex")}@Example.org`, name: "Ada <b>L</b>", disabled: false };
});

/** Plays the browser + account service: startLogin, the fake "approves" with a code, returns the callback query. */
function authorize(): { query: URLSearchParams; state: string } {
  const { url, state } = startLogin();
  const u = new URL(url);
  const code = tok();
  fake.codes.set(code, { challenge: u.searchParams.get("code_challenge") ?? "", clientId: u.searchParams.get("client_id") ?? "", redirect: u.searchParams.get("redirect_uri") ?? "" });
  return { query: new URLSearchParams({ state, code }), state };
}

describe("readAccountsConfig", () => {
  const good = { WEB_ACCOUNTS_HOME: "https://accounts.example.org", WEB_ACCOUNTS_CLIENT_ID: "p2p-web", WEB_ACCOUNTS_REDIRECT_URL: "https://app.example.org/api/auth/account/callback", WEB_ACCOUNTS_GATEWAY_ID: "gw-1" };
  it("is off when nothing is set", () => expect(readAccountsConfig({})).toBeNull());
  it("accepts a good https set", () => expect(readAccountsConfig(good)?.gatewayId).toBe("gw-1"));
  it("needs all four together", () => expect(() => readAccountsConfig({ WEB_ACCOUNTS_HOME: good.WEB_ACCOUNTS_HOME })).toThrow(/together/));
  it.each([
    ["plain http home", { WEB_ACCOUNTS_HOME: "http://accounts.example.org" }],
    ["http on localhost name", { WEB_ACCOUNTS_HOME: "http://localhost:8443" }],
    ["user info in home", { WEB_ACCOUNTS_HOME: "https://a:b@accounts.example.org" }],
    ["query in home", { WEB_ACCOUNTS_HOME: "https://accounts.example.org/?x=1" }],
    ["bad client id", { WEB_ACCOUNTS_CLIENT_ID: "P2P Web" }],
    ["redirect on another path", { WEB_ACCOUNTS_REDIRECT_URL: "https://app.example.org/callback" }],
    ["http redirect off loopback", { WEB_ACCOUNTS_REDIRECT_URL: "http://app.example.org/api/auth/account/callback" }],
    ["bad gateway id", { WEB_ACCOUNTS_GATEWAY_ID: "GW 1" }],
  ])("refuses %s", (_n, over) => expect(() => readAccountsConfig({ ...good, ...over })).toThrow());
  it("allows loopback http (dev only)", () =>
    expect(readAccountsConfig({ ...good, WEB_ACCOUNTS_HOME: "http://127.0.0.1:8443", WEB_ACCOUNTS_REDIRECT_URL: "http://127.0.0.1:3000/api/auth/account/callback" })).not.toBeNull());
});

describe("sign-in", () => {
  it("is off without a data key", () => {
    delete process.env.WEB_DATA_KEY;
    expect(accountsEnabled()).toBe(false);
    expect(() => startLogin()).toThrow(/not set up/);
  });

  it("sends PKCE S256 and the account scope", () => {
    const u = new URL(startLogin().url);
    expect(u.origin + u.pathname).toBe(`${base}/authorize`);
    expect(u.searchParams.get("code_challenge_method")).toBe("S256");
    expect(u.searchParams.get("code_challenge")).toMatch(/^[A-Za-z0-9_-]{43}$/);
    expect(u.searchParams.get("scope")).toContain("account");
  });

  it("creates a password-less user, stores the refresh token sealed, and signs in again to the same user", async () => {
    const a = authorize();
    const first = await finishLogin(a.query, a.state);
    expect(first.created).toBe(true);
    expect(fake.lastResource).toBe(base);
    const user = get<{ email: string; name: string; role: string; password_hash: string }>("SELECT email,name,role,password_hash FROM users WHERE id=?", first.userId)!;
    expect(user.email).toBe(fake.account.email.toLowerCase());
    expect(user.name).not.toMatch(/[<>]/); // SECURITY: markup stripped from the remote name
    expect(user.role).toBe("user");
    expect(user.password_hash).toBe("!account");
    const link = get<{ refresh_enc: string }>("SELECT refresh_enc FROM account_links WHERE user_id=?", first.userId)!;
    const [stored] = [...fake.refresh];
    expect(link.refresh_enc).not.toContain(stored); // SECURITY: never in plaintext
    expect(open(link.refresh_enc, `account-refresh:${first.userId}`)).toBe(stored);
    expect(open(link.refresh_enc, "account-refresh:someone-else")).toBeNull(); // row swap fails
    expect(isAccountUser(first.userId)).toBe(true);

    const b = authorize();
    const again = await finishLogin(b.query, b.state);
    expect(again).toEqual({ userId: first.userId, created: false });
  });

  it("refuses a state that is not this browser's, and a replayed callback", async () => {
    const a = authorize();
    await expect(finishLogin(a.query, randomBytes(32).toString("base64url"))).rejects.toMatchObject({ code: "account_state" });
    await expect(finishLogin(a.query, null)).rejects.toMatchObject({ code: "account_state" });
    const b = authorize();
    await finishLogin(b.query, b.state);
    await expect(finishLogin(b.query, b.state)).rejects.toMatchObject({ code: "account_state" });
  });

  it("refuses an expired login", async () => {
    const a = authorize();
    run("UPDATE account_logins SET expires_at=?", now() - 1);
    await expect(finishLogin(a.query, a.state)).rejects.toMatchObject({ code: "account_state" });
  });

  it("reports a cancel from the home", async () => {
    await expect(finishLogin(new URLSearchParams({ error: "access_denied" }), "x")).rejects.toMatchObject({ code: "account_cancelled" });
  });

  it("refuses a profile that is not the token's account and revokes the session", async () => {
    fake.meId = "acct-other";
    const a = authorize();
    await expect(finishLogin(a.query, a.state)).rejects.toMatchObject({ code: "account_refused" });
    expect(fake.revoked).toHaveLength(1);
  });

  it("refuses while the home wants a password change", async () => {
    fake.passwordChange = true;
    const a = authorize();
    await expect(finishLogin(a.query, a.state)).rejects.toMatchObject({ code: "account_password_change" });
    expect(fake.revoked).toHaveLength(1);
  });

  it("never takes over a local password user with the same e-mail", async () => {
    const localId = uid();
    run("INSERT INTO users(id,email,name,role,password_hash,created_at) VALUES(?,?,?,?,?,?)", localId, fake.account.email.toLowerCase(), "Local", "admin", await hashPassword("a-long-local-password-1"), now());
    const a = authorize();
    await expect(finishLogin(a.query, a.state)).rejects.toMatchObject({ code: "account_email_taken", status: 409 });
    expect(get("SELECT user_id FROM account_links WHERE user_id=?", localId)).toBeUndefined();
    expect(fake.revoked).toHaveLength(1);
  });

  it("refuses a linked user an admin disabled", async () => {
    const a = authorize();
    const { userId } = await finishLogin(a.query, a.state);
    run("UPDATE users SET disabled=1 WHERE id=?", userId);
    const b = authorize();
    await expect(finishLogin(b.query, b.state)).rejects.toMatchObject({ code: "account_disabled" });
  });
});

describe("gateway tokens", () => {
  async function signedIn() {
    const a = authorize();
    return (await finishLogin(a.query, a.state)).userId;
  }

  it("refreshes once for concurrent calls, rotates the stored refresh token, and caches", async () => {
    const userId = await signedIn();
    const before = get<{ refresh_enc: string }>("SELECT refresh_enc FROM account_links WHERE user_id=?", userId)!.refresh_enc;
    const [t1, t2, t3] = await Promise.all([accountGatewayToken(userId), accountGatewayToken(userId), accountGatewayToken(userId)]);
    expect(fake.refreshCalls).toBe(1); // SECURITY: one rotation; a second would reuse the old token and kill the session
    expect(t1).toBe(t2);
    expect(t2).toBe(t3);
    expect(fake.lastResource).toBe("gw-test-1");
    const after = get<{ refresh_enc: string }>("SELECT refresh_enc FROM account_links WHERE user_id=?", userId)!.refresh_enc;
    expect(after).not.toBe(before);
    expect(open(after, `account-refresh:${userId}`)).toBe([...fake.refresh][0]);
    await accountGatewayToken(userId);
    expect(fake.refreshCalls).toBe(1);
  });

  it("ends the web sessions when the home refuses the refresh", async () => {
    const userId = await signedIn();
    createSession(userId);
    expect(get<{ n: number }>("SELECT COUNT(*) AS n FROM sessions WHERE user_id=?", userId)!.n).toBe(1);
    fake.refreshStatus = 400;
    await expect(accountGatewayToken(userId)).rejects.toMatchObject({ code: "account_signin_expired", status: 401 });
    expect(get<{ n: number }>("SELECT COUNT(*) AS n FROM sessions WHERE user_id=?", userId)!.n).toBe(0);
  });

  it("keeps the sign-in when the home is only busy", async () => {
    const userId = await signedIn();
    createSession(userId);
    fake.refreshStatus = 429;
    await expect(accountGatewayToken(userId)).rejects.toMatchObject({ code: "accounts_busy", status: 503 });
    expect(get<{ n: number }>("SELECT COUNT(*) AS n FROM sessions WHERE user_id=?", userId)!.n).toBe(1);
  });

  it("revokes at the home on sign-out", async () => {
    const userId = await signedIn();
    const [refresh] = [...fake.refresh];
    await signOutAccount(userId);
    expect(fake.revoked).toEqual([refresh]);
  });
});
