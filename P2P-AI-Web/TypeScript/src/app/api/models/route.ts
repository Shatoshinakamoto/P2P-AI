import { authed, json } from "@/lib/http";
import { listModels } from "@/lib/network";
import { servingModelTags } from "@/lib/engine";
import { gatewayEnabled, gatewayModels } from "@/lib/gateway";

export const GET = authed(async () => {
  if (gatewayEnabled()) {
    // Gateway mode: the model list is whatever the real nodes currently serve.
    const tags = await gatewayModels();
    return json({ source: "gateway", models: tags.map((t) => ({ id: t, tag: t, name: t, family: "gateway", params_b: 0, available: true })) });
  }
  const serving = new Set(servingModelTags());
  return json({ models: listModels().map((m) => ({ ...m, available: serving.has(m.tag) })) });
});
