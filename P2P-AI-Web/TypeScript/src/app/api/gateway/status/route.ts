// Admin-only gateway view: live clusters/nodes (/v1/status) and per-key usage caps (/v1/admin/usage).
// SECURITY: role=admin enforced server-side (ASVS V4); the gateway admin key stays on the server (CWE-522).
import { authed, json } from "@/lib/http";
import { gatewayEnabled, gatewayStatus, gatewayUsageAll } from "@/lib/gateway";

export const GET = authed(async () => {
  if (!gatewayEnabled()) return json({ enabled: false });
  const [status, usage] = await Promise.all([gatewayStatus(), gatewayUsageAll()]);
  return json({ enabled: true, status, usage: usage.usage });
}, { role: "admin" });
