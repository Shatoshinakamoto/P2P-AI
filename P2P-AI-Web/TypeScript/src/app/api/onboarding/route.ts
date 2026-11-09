// GET /api/onboarding - the signed-in user's first-step progress for the Getting started page (R-031).
// Response: { steps: [{ id, done, available, optional }], done, total } (src/lib/onboarding.ts).
// SECURITY: own account only (ctx.id, never a request value); booleans only, no ids or content (CWE-639, CWE-200,
// OWASP API3:2023). Same authentication as every other user route (session or web API key).
import { authed, json } from "@/lib/http";
import { onboardingState } from "@/lib/onboarding";

export const GET = authed(async (_req, ctx) => json(onboardingState(ctx.id)));
