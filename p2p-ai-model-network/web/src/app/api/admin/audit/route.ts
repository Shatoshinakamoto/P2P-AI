import { all } from "@/lib/db";
import { authed, json } from "@/lib/http";

export const GET = authed(async () => json({ entries: all("SELECT id,actor,action,detail,created_at FROM audit_log ORDER BY created_at DESC LIMIT 200") }), { role: "admin" });
