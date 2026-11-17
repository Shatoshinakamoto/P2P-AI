#!/usr/bin/env python3
"""Write a tiny, randomly initialised qwen3moe GGUF for stage-executor tests.

Purpose: exercise the qwen3moe (mixture-of-experts) forward pass of the sharded stage runtime without a 17 GB
download. The tokenizer metadata is copied from a real Qwen3 GGUF (--tokenizer-from) so llama.cpp can tokenize the
test prompt; every weight is random (fixed seed), so the text it generates is meaningless but deterministic.

Inputs: a trusted local Qwen3 GGUF (read only for its tokenizer.* keys). Output: one GGUF file.
Security: test fixture only, never shipped; no network access; reads only the named file (no path built from
untrusted input); numpy RNG is fine because nothing here is a secret.
Dependencies: gguf-py from the pinned llama.cpp checkout (passed with --gguf-py), numpy.
"""
import argparse, sys

def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--tokenizer-from", required=True, help="Qwen3 GGUF to copy tokenizer.* metadata from")
    ap.add_argument("--gguf-py", required=True, help="path to llama.cpp/gguf-py")
    ap.add_argument("--out", required=True)
    ap.add_argument("--seed", type=int, default=1234)
    ap.add_argument("--type", choices=["f32", "q8_0"], default="f32",
                    help="storage type of the weight matrices (norm vectors always stay f32)")
    ap.add_argument("--quantize", choices=["all", "experts", "non-experts"], default="all",
                    help="with --type q8_0: which matrices to quantize (the others stay f32)")
    a = ap.parse_args()
    sys.path.insert(0, a.gguf_py)
    import numpy as np
    import gguf

    src = gguf.GGUFReader(a.tokenizer_from)
    n_vocab = None
    w = gguf.GGUFWriter(a.out, "qwen3moe")
    # Copy every tokenizer key with its exact type.
    for f in src.fields.values():
        if not f.name.startswith("tokenizer."):
            continue
        t = f.types[0]
        if t == gguf.GGUFValueType.ARRAY:
            st = f.types[1]
            if st == gguf.GGUFValueType.STRING:
                vals = [bytes(f.parts[i]).decode("utf-8", "surrogateescape") for i in f.data]
            else:
                vals = [f.parts[i].tolist()[0] for i in f.data]
            if f.name == "tokenizer.ggml.tokens":
                n_vocab = len(vals)
            w.add_key_value(f.name, vals, t, sub_type=st)
        elif t == gguf.GGUFValueType.STRING:
            w.add_key_value(f.name, bytes(f.parts[f.data[0]]).decode("utf-8"), t)
        else:
            w.add_key_value(f.name, f.parts[f.data[0]].tolist()[0], t)
    assert n_vocab, "no tokenizer.ggml.tokens"

    E, H, KV, HD, L, NE, K, FF = 128, 4, 2, 32, 4, 8, 2, 64
    w.add_name("tiny-qwen3moe-test")
    w.add_block_count(L); w.add_context_length(4096); w.add_embedding_length(E)
    w.add_feed_forward_length(4 * E); w.add_head_count(H); w.add_head_count_kv(KV)
    w.add_key_length(HD); w.add_value_length(HD)
    w.add_layer_norm_rms_eps(1e-6); w.add_rope_freq_base(1000000.0)
    w.add_expert_count(NE); w.add_expert_used_count(K); w.add_expert_feed_forward_length(FF)
    w.add_file_type(0 if a.type == "f32" else 7)  # LLAMA_FTYPE_ALL_F32 / LLAMA_FTYPE_MOSTLY_Q8_0

    rng = np.random.default_rng(a.seed)
    def r(*shape, s=0.08):  # numpy shape is the reverse of ggml ne
        return (rng.standard_normal(shape) * s).astype(np.float32)
    def ones(n):
        return (1.0 + 0.1 * rng.standard_normal(n)).astype(np.float32)
    add = w.add_tensor
    def mat(name, arr):  # quantize matrices when asked; gguf-py stores the raw bytes with the ggml type
        is_exp = "_exps." in name
        pick = a.quantize == "all" or (a.quantize == "experts") == is_exp
        if a.type == "q8_0" and arr.ndim >= 2 and pick:
            q = gguf.quants.quantize(arr, gguf.GGMLQuantizationType.Q8_0)
            add(name, q, raw_shape=q.shape, raw_dtype=gguf.GGMLQuantizationType.Q8_0)
        else:
            add(name, arr)
    w.add_tensor = mat
    w.add_tensor("token_embd.weight", r(n_vocab, E, s=0.5))
    for i in range(L):
        b = f"blk.{i}."
        w.add_tensor(b + "attn_norm.weight", ones(E))
        w.add_tensor(b + "attn_q.weight", r(H * HD, E))
        w.add_tensor(b + "attn_k.weight", r(KV * HD, E))
        w.add_tensor(b + "attn_v.weight", r(KV * HD, E))
        w.add_tensor(b + "attn_q_norm.weight", ones(HD))
        w.add_tensor(b + "attn_k_norm.weight", ones(HD))
        w.add_tensor(b + "attn_output.weight", r(E, H * HD))
        w.add_tensor(b + "ffn_norm.weight", ones(E))
        w.add_tensor(b + "ffn_gate_inp.weight", r(NE, E, s=0.3))
        w.add_tensor(b + "ffn_gate_exps.weight", r(NE, FF, E, s=0.15))
        w.add_tensor(b + "ffn_up_exps.weight", r(NE, FF, E, s=0.15))
        w.add_tensor(b + "ffn_down_exps.weight", r(NE, E, FF, s=0.15))
    w.add_tensor("output_norm.weight", ones(E))
    w.add_tensor("output.weight", r(n_vocab, E, s=0.5))
    w.write_header_to_file(); w.write_kv_data_to_file(); w.write_tensors_to_file(); w.close()
    return 0

if __name__ == "__main__":
    sys.exit(main())
