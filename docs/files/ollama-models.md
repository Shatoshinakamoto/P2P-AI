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
