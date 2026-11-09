// GET /api/health - web liveness: the Next.js process answers and its SQLite database responds.
// It deliberately does NOT look at the gateway, nodes or models (that is GET /api/health/inference), so the
// container health check and orchestrator restarts depend only on the web app itself.
// SECURITY: public, IP rate-limited (CWE-400), returns a status word only (CWE-200).
import { get } from "@/lib/db";
import { json, open } from "@/lib/http";

export const GET = open(async () => {
  let ok = false;
  try {
    ok = !!get("SELECT 1 x");
  } catch {
    // SECURITY: fail closed with a generic body; the database error is not reflected (CWE-209).
    ok = false;
  }
  return json({ status: ok ? "ok" : "degraded", component: "web" }, ok ? 200 : 503);
}, 120, "health");
