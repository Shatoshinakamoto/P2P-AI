// /api/experimental/*: allow-listed proxy to the gateway's experimental routes as the signed-in user (src/lib/experimental.ts).
// SECURITY: authed() = session or API key, CSRF and Origin checks for browser writes; the path is matched against an
// allow-list; the body is limited and must be a JSON object (CWE-20, CWE-352, CWE-918).
import { authed, json } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { callExperimental, mapExperimental } from "@/lib/experimental";

type P = { path: string[] };

async function handle(req: Request, userId: string, p: P): Promise<Response> {
  const method = req.method;
  const target = mapExperimental(p.path, method);
  if (!target) throw new ApiError(404, "Not found", "not_found");
  let body: unknown;
  if (method !== "GET") {
    const text = await req.text();
    if (text.length > 16 * 1024) throw new ApiError(413, "Request body too large", "too_large");
    try { body = text ? JSON.parse(text) : {}; } catch { throw new ApiError(400, "Body must be valid JSON", "invalid_json"); }
    if (typeof body !== "object" || body === null || Array.isArray(body)) throw new ApiError(400, "Body must be a JSON object", "invalid_request");
  }
  const after = new URL(req.url).searchParams.get("after");
  const r = await callExperimental(userId, method, target, after, body);
  return json(r.data, r.status);
}

export const GET = authed<P>((req, ctx, p) => handle(req, ctx.id, p));
export const POST = authed<P>((req, ctx, p) => handle(req, ctx.id, p));
export const PUT = authed<P>((req, ctx, p) => handle(req, ctx.id, p));
