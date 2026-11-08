// GET /api/health/inference - inference readiness (gateway, nodes/peers, models, engine).
// Separate from GET /api/health (web liveness): a down gateway makes this return 503 but never makes the
// web container look dead, so orchestrators do not restart a healthy web app (NIST SC-5/SC-6 availability).
// SECURITY: public, IP rate-limited (CWE-400), cached for 10 s, verdicts only - no hosts, keys or node names
// (CWE-200). See docs/features/health-endpoints.md.
import { json, open } from "@/lib/http";
import { inferenceReadiness } from "@/lib/readiness";

export const GET = open(async () => {
  const r = await inferenceReadiness();
  return json(r, r.status === "ready" ? 200 : 503);
}, 60, "health-inference");
