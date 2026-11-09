// Generates vectors/vectors.json (fixed seed, fixed times) so Go and the other languages can verify the same bytes.
// INSECURE — DEV ONLY seed: the seed below is public test data, never a real key.
import { writeFileSync } from "node:fs";
import { GatewayKey, signAdvert, answerProbe } from "../src/index.js";

const key = new GatewayKey(Buffer.alloc(32, 7));
const advert = signAdvert(key, {
  endpoints: { api: "https://gw.example.org/", attach: "https://gw.example.org:8090/", probe: "https://gw.example.org/v1/probe" },
  node_gateway_id: "gw-1", node_public_key: "11".repeat(32), seq: 1, issued_at: 1800000000, expires_at: 1800003600, enrollment: "approval", offers_public: false, hub_url: "", hub_public_key: "",
  summary: { models: ["llama3.2:1b"], nodes: { private: 0, trusted: 1, public: 2 }, region: "eu" }, terms_url: "", contact: "",
});
const probe = answerProbe(key, "00112233445566778899aabbccddeeff", 1800000100);
writeFileSync(new URL("../../vectors/vectors.json", import.meta.url), JSON.stringify({ seed_hex: "07".repeat(32), now: 1800000100, advert, probe }, null, 2) + "\n");
