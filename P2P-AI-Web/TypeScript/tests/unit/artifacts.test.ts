// Tests for the Results relay (src/lib/artifacts.ts): the user's own key signs both calls, per-user keys are required,
// only a 32-hex id reaches the gateway, the list is reduced to known fields, and a download always leaves with fixed,
// safe headers (attachment, nosniff, octet-stream, sandbox CSP), whatever the gateway said.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/gateway-credentials", () => ({
  perUserKeysEnabled: vi.fn(() => true),
  userGatewayKey: vi.fn(async (id: string) => `key-of-${id}`),
}));
vi.mock("@/lib/gateway", () => ({ gatewayEnabled: vi.fn(() => true) }));
vi.mock("@/lib/config", () => ({ config: { gatewayUrl: "http://gw.test" } }));

import { downloadArtifact, listArtifacts, safeFileName, validArtifactId } from "@/lib/artifacts";
import { gatewayEnabled } from "@/lib/gateway";
import { perUserKeysEnabled } from "@/lib/gateway-credentials";

const id = "0123456789abcdef0123456789abcdef";
const sha = "ab".repeat(32);
const row = (over: Record<string, unknown> = {}) => ({
  id, object: "artifact", filename: "project.zip", bytes: 48213, sha256: sha, created_at: 1700000000, state: "available",
  source: "generated", job_id: "job_1", ...over,
});
const list = (rows: unknown[], status = 200) => new Response(JSON.stringify({ object: "list", data: rows }), { status });

describe("ids and file names", () => {
  it("accepts exactly 32 lower-case hex digits", () => {
    expect(validArtifactId(id)).toBe(true);
    for (const bad of ["", id.toUpperCase(), id.slice(1), id + "0", `${id.slice(2)}..`, "../etc/passwd", `${id.slice(1)}/`, `${id.slice(0, 31)}g`, `${id}\n`]) {
      expect(validArtifactId(bad), JSON.stringify(bad)).toBe(false);
    }
  });
  it("cleans a file name to a harmless one", () => {
    expect(safeFileName("project.zip", "x")).toBe("project.zip");
    expect(safeFileName('a"b\r\nSet-Cookie: x=1.html', "x")).toBe("a_b_Set-Cookie_x_1.html");
    expect(safeFileName("../../etc/passwd", "x")).toBe("etc_passwd");
    expect(safeFileName("...", "fallback")).toBe("fallback");
    expect(safeFileName(42, "fallback")).toBe("fallback");
    expect(safeFileName("a".repeat(500), "x")).toHaveLength(128);
  });
});

describe("listArtifacts", () => {
  const f = vi.fn();
  beforeEach(() => { vi.stubGlobal("fetch", f); f.mockReset(); vi.mocked(perUserKeysEnabled).mockReturnValue(true); vi.mocked(gatewayEnabled).mockReturnValue(true); });
  afterEach(() => vi.unstubAllGlobals());

  it("calls the gateway as the user, refuses redirects, and keeps known fields only", async () => {
    f.mockResolvedValue(list([row({ secret: "x", disk_path: "/data/x" }), row({ id: "1".repeat(32), created_at: 1800000000, filename: "newer.zip", source: "export", expires_at: 1900000000 })]));
    const r = await listArtifacts("u1");
    const [url, init] = f.mock.calls[0];
    expect(url).toBe("http://gw.test/v1/artifacts");
    expect(init.headers.Authorization).toBe("Bearer key-of-u1");
    expect(init.redirect).toBe("manual");
    expect(r.map((a) => a.name)).toEqual(["newer.zip", "project.zip"]); // newest first
    expect(r[0]).toMatchObject({ source: "export", expiresAt: 1900000000 });
    expect(r[1]).toEqual({ id, name: "project.zip", bytes: 48213, sha256: sha, createdAt: 1700000000, state: "available", source: "generated", jobId: "job_1", expiresAt: null });
    expect(JSON.stringify(r)).not.toContain("disk_path");
  });
  it("drops rows without a valid id and fixes wrong types", async () => {
    f.mockResolvedValue(list([row({ id: "../x" }), null, "str", row({ sha256: "zz", bytes: -5, state: "BAD STATE", source: 7, job_id: "a b", filename: 9 })]));
    const r = await listArtifacts("u1");
    expect(r).toHaveLength(1);
    expect(r[0]).toMatchObject({ sha256: "", bytes: 0, state: "unknown", source: "unknown", jobId: null, name: `artifact-${id.slice(0, 8)}` });
  });
  it("bounds the list and tolerates other shapes", async () => {
    f.mockResolvedValue(list(Array.from({ length: 500 }, (_, i) => row({ id: i.toString(16).padStart(32, "0") }))));
    expect(await listArtifacts("u1")).toHaveLength(200);
    f.mockResolvedValue(new Response(JSON.stringify({ data: "no" })));
    expect(await listArtifacts("u1")).toEqual([]);
    f.mockResolvedValue(new Response("<html>"));
    expect(await listArtifacts("u1")).toEqual([]);
  });
  it("fails closed without per-user keys or a gateway", async () => {
    vi.mocked(perUserKeysEnabled).mockReturnValue(false);
    await expect(listArtifacts("u1")).rejects.toMatchObject({ status: 503, code: "per_user_keys_required" });
    vi.mocked(perUserKeysEnabled).mockReturnValue(true);
    vi.mocked(gatewayEnabled).mockReturnValue(false);
    await expect(listArtifacts("u1")).rejects.toMatchObject({ status: 503, code: "gateway_disabled" });
    expect(f).not.toHaveBeenCalled();
  });
  it("reduces gateway errors and maps 401 to 502", async () => {
    f.mockResolvedValue(new Response(JSON.stringify({ error: { message: `${"x".repeat(300)}\nstack`, code: "Bad Code", trace: "secret" } }), { status: 403 }));
    const e = await listArtifacts("u1").catch((x) => x);
    expect(e).toMatchObject({ status: 403, code: "gateway_error" });
    expect(e.message).toHaveLength(200);
    expect(e.message).not.toContain("\n");
    f.mockResolvedValue(new Response("nope", { status: 401 }));
    await expect(listArtifacts("u1")).rejects.toMatchObject({ status: 502 });
    f.mockRejectedValue(new Error("ECONNREFUSED internal-host"));
    await expect(listArtifacts("u1")).rejects.toMatchObject({ status: 502, code: "gateway_unreachable" });
  });
});

describe("downloadArtifact", () => {
  const f = vi.fn();
  beforeEach(() => { vi.stubGlobal("fetch", f); f.mockReset(); vi.mocked(perUserKeysEnabled).mockReturnValue(true); vi.mocked(gatewayEnabled).mockReturnValue(true); });
  afterEach(() => vi.unstubAllGlobals());

  it("refuses a bad id before anything is sent", async () => {
    for (const bad of ["x", "../v1/admin/keys", id.toUpperCase(), `${id}/../..`]) {
      await expect(downloadArtifact("u1", bad), bad).rejects.toMatchObject({ status: 400 });
    }
    expect(f).not.toHaveBeenCalled();
  });
  it("relays the bytes with fixed headers, whatever the gateway claimed", async () => {
    f.mockResolvedValue(new Response("PK-bytes", {
      status: 200,
      headers: { "Content-Type": "text/html", "Content-Disposition": 'attachment; filename="evil<script>.html"', "Content-Length": "8", "X-Content-SHA256": sha, "Set-Cookie": "a=b", "Location": "http://evil" },
    }));
    const r = await downloadArtifact("u1", id);
    const [url, init] = f.mock.calls[0];
    expect(url).toBe(`http://gw.test/v1/artifacts/${id}/download`);
    expect(init.headers.Authorization).toBe("Bearer key-of-u1");
    expect(init.redirect).toBe("manual");
    expect(r.status).toBe(200);
    expect(await r.text()).toBe("PK-bytes");
    expect(r.headers.get("content-type")).toBe("application/octet-stream");
    expect(r.headers.get("content-disposition")).toBe('attachment; filename="evil_script_.html"');
    expect(r.headers.get("x-content-type-options")).toBe("nosniff");
    expect(r.headers.get("content-security-policy")).toBe("default-src 'none'; sandbox");
    expect(r.headers.get("cache-control")).toBe("private, no-store");
    expect(r.headers.get("content-length")).toBe("8");
    expect(r.headers.get("x-content-sha256")).toBe(sha);
    expect(r.headers.get("set-cookie")).toBeNull();
    expect(r.headers.get("location")).toBeNull();
  });
  it("falls back to a neutral name and drops odd length and checksum headers", async () => {
    f.mockResolvedValue(new Response("x", { status: 200, headers: { "Content-Length": "1e9", "X-Content-SHA256": "nothex" } }));
    const r = await downloadArtifact("u1", id);
    expect(r.headers.get("content-disposition")).toBe(`attachment; filename="artifact-${id.slice(0, 8)}"`);
    expect(r.headers.get("x-content-sha256")).toBeNull();
    expect(r.headers.get("content-length")).not.toBe("1e9");
  });
  it("turns gateway refusals into errors, never into a body", async () => {
    f.mockResolvedValue(new Response(JSON.stringify({ error: { message: "attachment not available (quarantined or rejected)", code: "attachment_not_ready" } }), { status: 409 }));
    await expect(downloadArtifact("u1", id)).rejects.toMatchObject({ status: 409, code: "attachment_not_ready" });
    f.mockResolvedValue(new Response(JSON.stringify({ error: { message: "artifact not found", code: "not_found" } }), { status: 404 }));
    await expect(downloadArtifact("u1", id)).rejects.toMatchObject({ status: 404, code: "not_found" });
    // A redirect answer is not followed or relayed.
    f.mockResolvedValue(new Response(null, { status: 302, headers: { Location: "http://evil" } }));
    await expect(downloadArtifact("u1", id)).rejects.toMatchObject({ status: 502 });
    // A 206 or other success code without the expected 200 is not relayed either.
    f.mockResolvedValue(new Response("part", { status: 206 }));
    await expect(downloadArtifact("u1", id)).rejects.toMatchObject({ status: 502 });
  });
  it("fails closed without per-user keys", async () => {
    vi.mocked(perUserKeysEnabled).mockReturnValue(false);
    await expect(downloadArtifact("u1", id)).rejects.toMatchObject({ code: "per_user_keys_required" });
    expect(f).not.toHaveBeenCalled();
  });
});
