# make_tiny_qwen3moe.py

Writes a tiny, randomly initialised Qwen3 mixture-of-experts GGUF (`general.architecture = "qwen3moe"`) so the
sharded stage runtime's MoE path can be tested without downloading a 17 GB model. Test tool only: it is not built,
packaged or shipped, and product code never reads its output.

Location: `P2P-AI-Distributed/CPP/tools/make_tiny_qwen3moe.py`. Feature: [sharded-inference.md, Qwen3 MoE](../../P2P-AI-Distributed/CPP/docs/features/sharded-inference.md#qwen3-moe-qwen3moe).

## Synopsis

```
python3 -I make_tiny_qwen3moe.py --tokenizer-from QWEN3.gguf --gguf-py LLAMA_CPP/gguf-py --out OUT.gguf
                                  [--type f32|q8_0] [--quantize all|experts|non-experts] [--seed N]
```

Privileges: none (an ordinary user). It reads one local file and writes one file. No network access.

## Options

| Option | Type | Default | Allowed | What it does |
|---|---|---|---|---|
| `--tokenizer-from` | path | none (required) | a Qwen3 GGUF | Copies every `tokenizer.*` key from this file, so llama.cpp can tokenize the test prompt. Nothing else is read from it. |
| `--gguf-py` | path | none (required) | a llama.cpp `gguf-py` folder | The gguf writer to use. Use the same llama.cpp checkout the runtime is built against. |
| `--out` | path | none (required) | any writable path | Output GGUF. Overwritten if it exists. |
| `--type` | choice | `f32` | `f32`, `q8_0` | Storage type of the weight matrices. Norm vectors always stay f32. |
| `--quantize` | choice | `all` | `all`, `experts`, `non-experts` | With `--type q8_0`: which matrices are quantized; the others stay f32. |
| `--seed` | int | `1234` | any | Seed of numpy's generator. The same seed and tokenizer file give a byte-identical output. |

Model shape (fixed): 4 layers, 128-wide, 4 query heads and 2 KV heads of 32, 8 experts with 2 active, expert FFN 64,
the tokenizer's vocabulary, separate `output.weight`.

## Security

- Inputs are local files the developer names; no path is built from untrusted data. Run with `python3 -I` so the
  script's directory and the environment do not change which modules load.
- The random weights are not secrets, so numpy's generator is fine here (no CSPRNG needed).
- The output is a test fixture. Do not serve it as a model: its output is meaningless.

Exit codes: 0 on success; non-zero (Python traceback) if an input is missing or is not a GGUF with tokenizer keys.

## Examples

```bash
# f32 fixture (the one whose split output must equal llama.cpp)
python3 -I P2P-AI-Distributed/CPP/tools/make_tiny_qwen3moe.py --tokenizer-from models/Qwen3-0.6B-Q8_0.gguf \
  --gguf-py ../llama.cpp/gguf-py --out models/tiny-qwen3moe-f32.gguf

# Q8_0 experts only, to exercise quantized mul_mat_id
python3 -I P2P-AI-Distributed/CPP/tools/make_tiny_qwen3moe.py --tokenizer-from models/Qwen3-0.6B-Q8_0.gguf \
  --gguf-py ../llama.cpp/gguf-py --type q8_0 --quantize experts --out models/tiny-qwen3moe-q8exp.gguf

# then
P2PGPU_TEST_MODEL=models/tiny-qwen3moe-f32.gguf P2PGPU_TEST_MODEL_SHA256=$(sha256sum models/tiny-qwen3moe-f32.gguf | cut -d' ' -f1) \
  build/test_sharded
```

With Qwen3-0.6B-Q8_0 (Hugging Face `Qwen/Qwen3-0.6B-GGUF`, revision 23749fef) as the tokenizer source and seed 1234, the
outputs have these SHA-256 values: f32 `b4fb2de6…ce790`, q8_0 all `417f67b4…4c925`, q8_0 experts `f877f8e0…642bb`.

Note: on a random model the top two logits are often nearly tied, so a quantized fixture can pick a different token
from llama.cpp after a few steps (llama.cpp uses an f16 KV cache, the stage runtime f32). The f32 fixture is the
exact check.
