import { authed, json } from "@/lib/http";
import { servingModelTags } from "@/lib/engine";
import { listModels } from "@/lib/network";

export const GET = authed(async () => {
  const serving = new Set(servingModelTags());
  return json({ object: "list", data: listModels().filter((m) => serving.has(m.tag)).map((m) => ({ id: m.tag, object: "model", created: 0, owned_by: "p2p-network", context_window: m.context_k * 1024 })) });
});
