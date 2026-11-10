// GET /api/artifacts: the signed-in user's run outputs and exports from the gateway (src/lib/artifacts.ts).
// SECURITY: authed() = session or API key; the user's own gateway key signs the call (CWE-639); read only.
import { authed, json } from "@/lib/http";
import { listArtifacts } from "@/lib/artifacts";

export const GET = authed((_req, ctx) => listArtifacts(ctx.id).then((data) => json({ data })));
