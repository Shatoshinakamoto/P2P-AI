// Admin-only network view from a decentralized gateway: own node counts, other gateways with reputation, recommendations,
// attach-a-node settings and federation state (src/lib/network-view.ts).
// SECURITY: role=admin enforced server-side (ASVS V4, CWE-602); the gateway admin key stays on the server (CWE-522);
// the response is allow-list shaped (CWE-20, OWASP API3).
import { authed, json } from "@/lib/http";
import { gatewayEnabled } from "@/lib/gateway";
import { loadNetworkView } from "@/lib/network-view";

export const GET = authed(async () => {
  if (!gatewayEnabled()) return json({ enabled: false });
  return json({ enabled: true, ...(await loadNetworkView()) });
}, { role: "admin" });
