import { authed, json } from "@/lib/http";
import { servingModelTags } from "@/lib/engine";
import { listModels } from "@/lib/network";

// Ollama-compatible model list (GET /api/tags).
export const GET = authed(async () => {
  const serving = new Set(servingModelTags());
  return json({
    models: listModels().filter((m) => serving.has(m.tag)).map((m) => ({
      name: m.tag, model: m.tag, modified_at: new Date(0).toISOString(), size: Math.round(m.vram_gb * 1e9), digest: "",
      details: { family: m.family, parameter_size: `${m.params_b}B`, quantization_level: m.quantization },
    })),
  });
});
