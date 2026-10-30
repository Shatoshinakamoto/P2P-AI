import { z } from "zod";
import { audit, DEFAULT_SETTINGS, getSettings, setSetting } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";

export const GET = authed(async () => json({ settings: getSettings() }), { role: "admin" });

// Only known keys, numeric-string values: prevents arbitrary key injection into the settings table.
const schema = z.record(z.string().max(64), z.union([z.string().max(64), z.number()]));
export const PATCH = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  for (const [k, v] of Object.entries(b)) {
    if (!(k in DEFAULT_SETTINGS)) continue;
    const n = Number(v);
    if (!Number.isFinite(n) || n < 0 || n > 1e12) continue;
    setSetting(k, String(Math.floor(n)));
  }
  audit(ctx.id, "settings_update", JSON.stringify(b));
  return json({ settings: getSettings() });
}, { role: "admin" });
