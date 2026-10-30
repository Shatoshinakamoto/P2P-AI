import { get } from "@/lib/db";
import { json, open } from "@/lib/http";

export const GET = open(async () => {
  const ok = !!get("SELECT 1 x");
  return json({ status: ok ? "ok" : "degraded" }, ok ? 200 : 503);
}, 120, "health");
