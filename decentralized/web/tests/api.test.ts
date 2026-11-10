// File: decentralized/web/tests/api.test.ts
// Purpose: tests of the API client: SSE parsing, key handling (header only), error mapping, path encoding, streaming.
import { describe, expect, it, vi } from "vitest";
import { Api, ApiError, deltaOf, parseSSE } from "../src/api";

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("parseSSE", () => {
  it("returns complete events and keeps the unfinished rest", () => {
    const r = parseSSE('data: {"a":1}\n\ndata: {"b":2}\n\ndata: {"c"');
    expect(r.events).toEqual(['{"a":1}', '{"b":2}']); expect(r.rest).toBe('data: {"c"');
  });
  it("handles CRLF, [DONE], comments and multi-line data", () => {
    expect(parseSSE("data: x\r\n\r\n: ping\n\ndata: [DONE]\n\n").events).toEqual(["x", "[DONE]"]);
    expect(parseSSE("data: a\ndata: b\n\n").events).toEqual(["a\nb"]);
  });
});

describe("deltaOf", () => {
  it("reads delta and message content and ignores everything else", () => {
    expect(deltaOf('{"choices":[{"delta":{"content":"hi"}}]}')).toBe("hi");
    expect(deltaOf('{"choices":[{"message":{"content":"all"}}]}')).toBe("all");
    for (const bad of ["[DONE]", "{", "{}", '{"choices":[{"delta":{"content":5}}]}', '{"choices":[]}']) expect(deltaOf(bad)).toBe("");
  });
});

describe("Api", () => {
  it("sends the key only in the Authorization header, never in the URL, and omits cookies", async () => {
    const f = vi.fn(async () => json({ data: [{ id: "m1" }] }));
    expect(await new Api("sekret-key-123", f as any).models()).toEqual(["m1"]);
    const [url, init] = f.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/v1/models"); expect(url).not.toContain("sekret"); expect((init.headers as any).Authorization).toBe("Bearer sekret-key-123"); expect(init.credentials).toBe("omit");
  });
  it("maps gateway errors to ApiError with message and code, and survives a non-JSON failure", async () => {
    const a = new Api("k", (async () => json({ error: { message: "quota exceeded", code: "quota_exceeded" } }, 429)) as any);
    await expect(a.projects()).rejects.toMatchObject({ status: 429, message: "quota exceeded", code: "quota_exceeded" });
    const b = new Api("k", (async () => new Response("<html>boom</html>", { status: 502 })) as any);
    await expect(b.projects()).rejects.toBeInstanceOf(ApiError);
  });
  it("encodes project ids and file path segments", async () => {
    const f = vi.fn(async () => json({}));
    const a = new Api("k", f as any);
    await a.putFile("prj-1", "my docs/ä b#.txt", new Blob(["x"]));
    expect((f.mock.calls[0] as any)[0]).toBe("/v1/projects/prj-1/files/my%20docs/%C3%A4%20b%23.txt");
    await a.deleteProject("../x"); expect((f.mock.calls[1] as any)[0]).toBe("/v1/projects/..%2Fx");
  });
  it("isAdmin is false for 403 and true for 200, and rethrows other errors", async () => {
    expect(await new Api("k", (async () => json({}, 200)) as any).isAdmin()).toBe(true);
    expect(await new Api("k", (async () => json({ error: { message: "no" } }, 403)) as any).isAdmin()).toBe(false);
    await expect(new Api("k", (async () => json({ error: { message: "no" } }, 401)) as any).isAdmin()).rejects.toMatchObject({ status: 401 });
  });
  it("streams chat text across chunk boundaries and sends the project field", async () => {
    const enc = new TextEncoder();
    const body = new ReadableStream({ start(c) {
      c.enqueue(enc.encode('data: {"choices":[{"delta":{"content":"Hel')); c.enqueue(enc.encode('lo"}}]}\n\ndata: {"choices":[{"delta":{"content":" world"}}]}\n\n'));
      c.enqueue(enc.encode("data: [DONE]\n\n")); c.close();
    } });
    const f = vi.fn(async () => new Response(body, { status: 200 }));
    const got: string[] = [];
    const full = await new Api("k", f as any).chat([{ role: "user", content: "hi" }], { model: "m", project: "prj-1", onDelta: (t) => got.push(t) });
    expect(full).toBe("Hello world"); expect(got).toEqual(["Hello", " world"]);
    expect(JSON.parse(((f.mock.calls[0] as any)[1] as RequestInit).body as string)).toMatchObject({ model: "m", stream: true, project: "prj-1" });
  });
});

it("admin second factor: isAdmin accepts a missing factor, totpLogin stores the session and sends it only on admin paths", async () => {
  const seen: Record<string, string | undefined>[] = [];
  const f = (async (url: string, init: any) => {
    seen.push({ url, session: init.headers["X-P2P-Admin-Session"] });
    if (url === "/v1/admin/totp/login") return new Response(JSON.stringify({ session: "adm-abc" }), { status: 200 });
    if (url === "/v1/admin/keys" && !init.headers["X-P2P-Admin-Session"]) return new Response(JSON.stringify({ error: { message: "second factor required", code: "second_factor_required" } }), { status: 401 });
    return new Response("{}", { status: 200 });
  }) as unknown as typeof fetch;
  const api = new Api("k", f);
  expect(await api.isAdmin()).toBe(true);
  await api.totpLogin("123456");
  await api.models();
  await api.isAdmin();
  expect(seen.find((s) => s.url === "/v1/models")!.session).toBeUndefined(); // the session never goes to non-admin paths
  expect(seen.at(-1)!.session).toBe("adm-abc");
});
