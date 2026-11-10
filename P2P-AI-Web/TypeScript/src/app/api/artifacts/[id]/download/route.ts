// GET /api/artifacts/{id}/download: streams one of the signed-in user's artifacts (src/lib/artifacts.ts).
// SECURITY: authed(); the id is checked against its exact format before it reaches the gateway, the user's own gateway
// key signs the call, and the response always carries attachment/nosniff/sandbox headers (CWE-639, CWE-20, CWE-79).
import { authed } from "@/lib/http";
import { downloadArtifact } from "@/lib/artifacts";

type P = { id: string };

export const GET = authed<P>((_req, ctx, p) => downloadArtifact(ctx.id, p.id));
