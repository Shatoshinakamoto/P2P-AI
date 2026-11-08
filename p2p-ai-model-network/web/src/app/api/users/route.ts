import { all } from "@/lib/db";
import { authed, json } from "@/lib/http";
import { getLimits } from "@/lib/usage";
import { gatewayKeyInfo } from "@/lib/gateway-credentials";
import { mfaUserIds } from "@/lib/mfa";

export const GET = authed(async () => {
  const users = all<{ id: string; email: string; name: string; role: string; disabled: number; created_at: number }>(
    "SELECT id,email,name,role,disabled,created_at FROM users ORDER BY created_at");
  const mfa = mfaUserIds();
  return json({ users: users.map((u) => ({ ...u, limits: getLimits(u.id), gatewayKey: gatewayKeyInfo(u.id), mfa: mfa.has(u.id) })) });
}, { role: "admin" });
