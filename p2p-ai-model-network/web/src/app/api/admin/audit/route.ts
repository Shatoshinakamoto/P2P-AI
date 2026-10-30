import { all } from "@/lib/db";
import { authed, json } from "@/lib/http";

export const GET = authed(async () => json({ entries: all("SELECT id, actor, action, detail, at AS created_at FROM audit_log ORDER BY at DESC LIMIT 200") }), { role: "admin" });
