import { authed, json } from "@/lib/http";
import { listModels } from "@/lib/network";
import { servingModelTags } from "@/lib/engine";

export const GET = authed(async () => {
  const serving = new Set(servingModelTags());
  return json({ models: listModels().map((m) => ({ ...m, available: serving.has(m.tag) })) });
});
