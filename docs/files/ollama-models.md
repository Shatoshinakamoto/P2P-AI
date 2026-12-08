# deploy/ollama-models.json

The reviewed list of Ollama models `scripts/ollama_models.py` may choose. Added 2026-11-10 (Pheonix).

| Key | Meaning |
|---|---|
| `local[].tag` | Ollama library tag, pulled over the internet (letters, digits, `. _ - :`). |
| `local[].size_gb` | Approximate download; a model needs about 1.3x of fast memory. Sizes are from memory: check with `ollama show`. |
| `local[].role` | `embed`, `fast`, `general` or `coder`. |
| `local[].tools` | Supports tool calling (toolkits need it). |
| `cloud[]` | Models run on Ollama's servers (`*-cloud` tags); only listed with `--allow-cloud`, need `ollama signin`. |

Entries (all added 2026-11-10 by Pheonix's request): `nomic-embed-text` (context pool embeddings), `llama3.2:1b` (smoke tests),
Qwen 2.5 general and coder in 3b/7b/14b/32b, `llama3.3:70b`, cloud `gpt-oss:120b-cloud`. The cloud entry is an **assumed reading** of
the request for a "beam:cloud" model; if beam.cloud (the serverless GPU service) was meant, say so and it will be wired as a
remote endpoint instead. Change entries through a reviewed commit; a cloud entry sends prompts off the machine.

**License note (2026-12-04, finding L-F1).** `qwen2.5:3b` and `qwen2.5-coder:3b` are under the **Qwen Research
License, which is non-commercial only** (§2.a; model cards on Hugging Face). The other Qwen 2.5 sizes listed here are
Apache-2.0: 7b and 14b were read, 32b follows the family rule. On a network that serves commercial users, leave the
3b entries out or replace them, for example with the 1.5b sizes (re-check their cards). License-aware routing
([brainstorm/14](../brainstorm/20-license-aware-routing.md), ADR-056) will make the gateway refuse such models for
commercial projects. **Done 2026-12-08:** both entries carry `"licence": "qwen-research"`, `scripts/ollama_models.py --commercial-only` leaves them out, and the gateway refuses them for commercial requests by their registry flags.
