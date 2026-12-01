// Generates vectors/vectors.json (fixed seed, fixed times) so Go and the other languages can verify the same bytes.
// INSECURE — DEV ONLY seed: the seed below is public test data, never a real key.
import { writeFileSync } from "node:fs";
import { GatewayKey, signAdvert, answerProbe, canonicalize, REACH_SUFFIX } from "../src/index.js";

const key = new GatewayKey(Buffer.alloc(32, 7));
const advert = signAdvert(key, {
  endpoints: { api: "https://gw.example.org/", attach: "https://gw.example.org:8090/", probe: "https://gw.example.org/v1/probe" },
  node_gateway_id: "gw-1", node_public_key: "11".repeat(32), seq: 1, issued_at: 1800000000, expires_at: 1800003600, enrollment: "approval", offers_public: false, hub_url: "", hub_public_key: "",
  summary: { models: ["llama3.2:1b"], nodes: { private: 0, trusted: 1, public: 2 }, region: "eu" }, terms_url: "", contact: "",
});
// ADR-026 (2026-11-16): a gateway behind NAT, reached through a relay; plus records every parser must refuse.
const relayHost = key.id + REACH_SUFFIX;
const reachBody: Record<string, any> = {
  endpoints: { api: `https://${relayHost}/`, attach: `https://${relayHost}:8090/`, probe: `https://${relayHost}/v1/probe` },
  node_gateway_id: "gw-1", node_public_key: "11".repeat(32), seq: 2, issued_at: 1800000000, expires_at: 1800003600, enrollment: "approval", offers_public: false, hub_url: "", hub_public_key: "",
  summary: { models: ["llama3.2:1b"], nodes: { private: 0, trusted: 1, public: 2 }, region: "eu" }, terms_url: "", contact: "",
  reach: { relays: ["https://relay.example.org/"], rendezvous: ["https://hub.example.org/"] },
};
const advert_reach = signAdvert(key, reachBody as any);
// Signs any body, valid or not, so the refusal cases carry a good signature and must fail on shape alone.
function signRaw(body: Record<string, unknown>): string {
  const a: Record<string, unknown> = { v: 1, gateway_id: key.id, public_key: key.publicKey.toString("base64"), ...body };
  for (const k of Object.keys(a)) if (a[k] === undefined) delete a[k];
  a.sig = key.sign(Buffer.from("P2PAD-V1\n" + canonicalize(a))).toString("base64");
  return canonicalize(a);
}
const plainEndpoints = { api: "https://gw.example.org/", attach: "https://gw.example.org:8090/", probe: "https://gw.example.org/v1/probe" };
const other = "0".repeat(40) + REACH_SUFFIX;
const advert_reach_refused = [
  { name: "relay_name_without_reach", error: "bad_endpoint", text: signRaw({ ...reachBody, reach: undefined }) },
  { name: "relay_name_of_other_gateway", error: "bad_endpoint", text: signRaw({ ...reachBody, endpoints: { ...reachBody.endpoints, attach: `https://${other}:8090/` } }) },
  { name: "reach_without_relays", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: { relays: [], rendezvous: [] } }) },
  { name: "reach_unknown_key", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: { relays: ["https://relay.example.org/"], rendezvous: [], turn: [] } }) },
  { name: "reach_missing_rendezvous", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: { relays: ["https://relay.example.org/"] } }) },
  { name: "reach_private_relay", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: { relays: ["https://192.168.1.10/"], rendezvous: [] } }) },
  { name: "reach_http_relay", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: { relays: ["http://relay.example.org/"], rendezvous: [] } }) },
  { name: "reach_relay_is_relay_name", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: { relays: [`https://${relayHost}/`], rendezvous: [] } }) },
  { name: "reach_duplicate_relay", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: { relays: ["https://relay.example.org/", "https://relay.example.org/"], rendezvous: [] } }) },
  { name: "reach_five_relays", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: { relays: ["https://r1.example.org/", "https://r2.example.org/", "https://r3.example.org/", "https://r4.example.org/", "https://r5.example.org/"], rendezvous: [] } }) },
  { name: "reach_not_object", error: "bad_shape", text: signRaw({ ...reachBody, endpoints: plainEndpoints, reach: ["https://relay.example.org/"] }) },
];
// ADR-028 client side (2026-11-17): a gateway listed for users; plus client_access records every parser must refuse.
const clientAccess = { mode: "signup", api_url: "https://gw.example.org/", signup_url: "https://gw.example.org/signup",
  features: ["chat", "openai_api"], terms_url: "https://gw.example.org/terms", logs_prompts: true, retention_days: 30 };
const clientBody: Record<string, any> = { ...reachBody, endpoints: plainEndpoints, reach: undefined, seq: 3, client_access: clientAccess };
delete clientBody.reach;
const advert_client = signAdvert(key, clientBody as any);
const ca = (over: Record<string, unknown>) => signRaw({ ...clientBody, client_access: { ...clientAccess, ...over } });
const advert_client_refused = [
  { name: "client_unknown_mode", error: "bad_shape", text: ca({ mode: "open" }) },
  { name: "client_key_with_signup_url", error: "bad_shape", text: ca({ mode: "key" }) },
  { name: "client_signup_without_url", error: "bad_shape", text: ca({ signup_url: "" }) },
  { name: "client_private_api", error: "bad_shape", text: ca({ api_url: "https://10.0.0.5/" }) },
  { name: "client_http_api", error: "bad_shape", text: ca({ api_url: "http://gw.example.org/" }) },
  { name: "client_relay_name_api", error: "bad_shape", text: ca({ api_url: `https://${relayHost}/` }) },
  { name: "client_unknown_feature", error: "bad_shape", text: ca({ features: ["chat", "train"] }) },
  { name: "client_no_features", error: "bad_shape", text: ca({ features: [] }) },
  { name: "client_repeated_feature", error: "bad_shape", text: ca({ features: ["chat", "chat"] }) },
  { name: "client_retention_without_logs", error: "bad_shape", text: ca({ logs_prompts: false, retention_days: 5 }) },
  { name: "client_retention_too_long", error: "bad_shape", text: ca({ retention_days: 3651 }) },
  { name: "client_logs_not_bool", error: "bad_shape", text: ca({ logs_prompts: "no" }) },
  { name: "client_unknown_key", error: "bad_shape", text: ca({ free_tier: true }) },
  { name: "client_not_object", error: "bad_shape", text: signRaw({ ...clientBody, client_access: "signup" }) },
];
// ADR-037 P3c (2026-12-01): a gateway that runs its own sandbox; plus offers records every parser must refuse.
const offersBody: Record<string, any> = { ...clientBody, seq: 4, offers: { sandbox: true } };
delete offersBody.client_access;
const advert_offers = signAdvert(key, offersBody as any);
const off = (offers: unknown) => signRaw({ ...offersBody, offers });
const advert_offers_refused = [
  { name: "offers_not_object", error: "bad_shape", text: off(true) },
  { name: "offers_empty", error: "bad_shape", text: off({}) },
  { name: "offers_sandbox_not_bool", error: "bad_shape", text: off({ sandbox: "yes" }) },
  { name: "offers_unknown_key", error: "bad_shape", text: off({ sandbox: true, gpu: true }) },
  { name: "offers_array", error: "bad_shape", text: off(["sandbox"]) },
];
const probe = answerProbe(key, "00112233445566778899aabbccddeeff", 1800000100);
// ADR-037 P4 (2026-12-01): a gateway that pins its TLS leaf in the signed advert; plus pins every parser must refuse.
const pinBody: Record<string, any> = { ...offersBody, seq: 5, tls_pin_sha256: "ab".repeat(32) };
const advert_tls_pin = signAdvert(key, pinBody as any);
const pin = (tls_pin_sha256: unknown) => signRaw({ ...pinBody, tls_pin_sha256 });
const advert_tls_pin_refused = [
  { name: "pin_uppercase", error: "bad_shape", text: pin("AB".repeat(32)) },
  { name: "pin_short", error: "bad_shape", text: pin("ab".repeat(31)) },
  { name: "pin_long", error: "bad_shape", text: pin("ab".repeat(33)) },
  { name: "pin_not_hex", error: "bad_shape", text: pin("zz".repeat(32)) },
  { name: "pin_empty", error: "bad_shape", text: pin("") },
  { name: "pin_not_string", error: "bad_shape", text: pin(1) },
];
writeFileSync(new URL("../../vectors/vectors.json", import.meta.url), JSON.stringify({ seed_hex: "07".repeat(32), now: 1800000100, advert, probe, advert_reach, advert_reach_refused, advert_client, advert_client_refused, advert_offers, advert_offers_refused, advert_tls_pin, advert_tls_pin_refused }, null, 2) + "\n");
