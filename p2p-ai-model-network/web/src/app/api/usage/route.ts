import { authed, json } from "@/lib/http";
import { getLimits, usageSummary } from "@/lib/usage";

// Own usage + limits for everyone; admins may request the network-wide view with ?scope=all.
export const GET = authed(async (req, ctx) => {
  const url = new URL(req.url);
  const days = Math.min(90, Math.max(1, Number(url.searchParams.get("days")) || 30));
  const all = url.searchParams.get("scope") === "all" && ctx.role === "admin";
  return json({ limits: getLimits(ctx.id), ...usageSummary(all ? null : ctx.id, days), scope: all ? "all" : "me" });
});
