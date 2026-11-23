// stage_head_main.cpp -- `p2p_stage_head`: run the head stage of a two-stage sharded model with a
// gateway-signed plan, against a `p2p_stage_worker` tail over mTLS.
//
// Purpose: the head-side driver of distributed inference (REQUIREMENTS R-007). It takes the plan the gateway
//   signed (POST /v1/admin/plans, field plan_b64, saved to a file), checks it, loads only the plan's stage-0
//   layers of a pinned GGUF file plus the tokenizer, dials the tail, generates greedily and prints the text.
// Usage: see docs/commands/p2p-stage-head.md for every flag. Exit codes: 0 generated, 1 runtime error (model
//   load, connect, session failure), 2 usage, configuration or plan error (bad flags, unusable seed or trust
//   file, plan refused).
// Inputs and trust boundaries, controls: see stage_head.hpp. In short: the plan is verified (pinned gateway key,
//   lifetime, model digest, own stage) before the model is loaded or the network is touched; mTLS with the
//   tail's certificate SPIFFE peer id bound to the plan; every tail frame signed; deadlines on connect, send and receive;
//   no plaintext mode; the prompt comes from a file or stdin, never argv, and is never logged; model output is
//   filtered of terminal control characters. stdout carries only the generated text; stderr carries
//   sanitized status lines. Run it as an unprivileged user.
// Build: POSIX with OpenSSL. Real compute needs -DP2PGPU_WITH_LLAMA=ON (GgmlStageExecutor, LlamaTokenizer);
//   without it the binary still builds and exits 1 with an explicit message when it tries to load the model.
#include <chrono>
#include <csignal>
#include <cstdio>
#include <string>
#include <vector>

#include "p2pgpu/ggml_stage.hpp"
#include "p2pgpu/stage_head.hpp"
#include "p2pgpu/stage_worker.hpp"  // load_identity_seed, load_trust_file, sanitize_for_log

using namespace p2pgpu;

namespace {
void usage() {
  std::fprintf(stderr,
               "usage: p2p_stage_head --connect IPV4:PORT --ca CA.pem --cert NODE.pem --key NODE.key [--crl CRL.pem]\n"
               "         [--trust-domain DOMAIN]\n"
               "         --peer-id ID --identity-seed SEED.hex --trust TRUST.txt --trusted-gateway ID...\n"
               "         --plan PLAN.b64 --model MODEL.gguf --model-sha256 HEX --prompt-file PATH|- [--prompt-format raw|chatml]\n"
               "         [--max-new-tokens N] [--n-ctx N] [--max-model-bytes N] [--threads N] [--backend cpu|vulkan|rocm|cuda|metal] [--gpu-device N]\n"
               "         [--connect-timeout-ms N] [--recv-timeout-ms N] [--send-timeout-ms N]\n"
               "See docs/commands/p2p-stage-head.md.\n");
}

int64_t now_s() {
  return std::chrono::duration_cast<std::chrono::seconds>(std::chrono::system_clock::now().time_since_epoch()).count();
}
}  // namespace

int main(int argc, char** argv) {
  std::vector<std::string> args(argv + 1, argv + argc);
  if (args.empty() || (args.size() == 1 && (args[0] == "--help" || args[0] == "-h"))) {
    usage();
    return args.empty() ? 2 : 0;
  }
  auto opt = parse_stage_head_args(args);
  if (!opt.ok()) {
    std::fprintf(stderr, "error: %s\n", opt.error().detail.c_str());
    usage();
    return 2;
  }
  const StageHeadOptions& o = opt.value();

  // Keys, trust and the plan first: each is a configuration problem (exit 2) found before the slow model load.
  auto identity = load_identity_seed(o.identity_seed_path);
  if (!identity.ok()) { std::fprintf(stderr, "error: %s\n", identity.error().detail.c_str()); return 2; }
  Ed25519Verifier verifier;
  auto keys = load_trust_file(o.trust_path, verifier);
  if (!keys.ok()) { std::fprintf(stderr, "error: %s\n", keys.error().detail.c_str()); return 2; }
  for (const auto& gw : o.trusted_gateways) {
    // SECURITY: a trusted gateway without a pinned key could never verify a plan; refuse the ambiguity.
    if (!verifier.has_key(gw)) {
      std::fprintf(stderr, "error: trusted gateway '%s' has no key in the trust file\n", gw.c_str());
      return 2;
    }
  }
  auto plan = load_plan_file(o.plan_path);
  if (!plan.ok()) {
    std::fprintf(stderr, "error: plan refused [%s]: %s\n", to_string(plan.error().code), plan.error().detail.c_str());
    return 2;
  }
  const ExecutionPlan& P = plan.value();
  // SECURITY: the head authorizes the plan itself before doing any work for it (CWE-345, NIST AC-3).
  auto mine = authorize_head_plan(P, o, verifier, now_s());
  if (!mine.ok()) {
    std::fprintf(stderr, "error: plan refused [%s]: %s\n", to_string(mine.error().code), mine.error().detail.c_str());
    return 2;
  }
  auto prompt_text = read_prompt(o.prompt_path);
  if (!prompt_text.ok()) { std::fprintf(stderr, "error: %s\n", prompt_text.error().detail.c_str()); return 2; }

  // Exactly the plan's stage-0 layers. SECURITY: the file is hashed and must match --model-sha256 (which the
  // plan named) and is structurally validated before ggml parses it (CWE-494, CWE-20).
  GgmlStageConfig gcfg;
  gcfg.model = o.model_path;
  gcfg.layer_begin = mine.value().layer_begin;
  gcfg.layer_end = mine.value().layer_end;
  gcfg.n_ctx = o.n_ctx;
  gcfg.n_threads = o.threads;
  gcfg.backend = o.backend;
  gcfg.gpu_device_index = o.gpu_device;
  gcfg.expected_sha256 = o.model_sha256;
  gcfg.max_model_bytes = o.max_model_bytes;  // SECURITY: bounded file size (CWE-770)
  auto compute = GgmlStageExecutor::load(gcfg);
  if (!compute.ok()) {
    std::fprintf(stderr, "error: model load failed [%s]: %s\n", to_string(compute.error().code),
                 compute.error().detail.c_str());
    return 1;
  }
  // Operator-facing record of where the stage runs (no paths or secrets; device names come from the driver).
  std::fprintf(stderr, "stage layers %u:%u on %s (backend %s): weights %llu MiB (%llu MiB of them in host memory), kv cache %llu MiB\n",
               compute.value()->layer_begin(), compute.value()->layer_end(), compute.value()->device_name().c_str(),
               compute.value()->backend_name().c_str(),
               static_cast<unsigned long long>(compute.value()->weight_bytes() >> 20),
               static_cast<unsigned long long>(compute.value()->host_weight_bytes() >> 20),
               static_cast<unsigned long long>(compute.value()->kv_bytes() >> 20));
  // The tokenizer (vocabulary only) is loaded after the digest check above, so llama.cpp only parses a file
  // that matched the pin. SECURITY-WARNING: the path is opened again here; keep the model directory writable
  // only by its owner so the file cannot be swapped between the two opens (CWE-367).
  auto tok = LlamaTokenizer::load(o.model_path);
  if (!tok.ok()) {
    std::fprintf(stderr, "error: tokenizer load failed [%s]: %s\n", to_string(tok.error().code), tok.error().detail.c_str());
    return 1;
  }
  if (compute.value()->n_layer() != P.model.layer_count) {
    std::fprintf(stderr, "error: the model has %u layers but the plan says %u\n", compute.value()->n_layer(),
                 P.model.layer_count);
    return 2;
  }
  // Raw text, or chat turns rendered as ChatML with the markers inserted by token id (ggml_stage.hpp).
  Result<std::vector<int32_t>> prompt = Err(ErrorCode::InvalidArgument, "prompt");
  if (o.chat_prompt) {
    auto turns = parse_chat_prompt(prompt_text.value());
    if (!turns.ok()) { std::fprintf(stderr, "error: %s\n", turns.error().detail.c_str()); return 2; }
    std::vector<ChatTurn> chat;
    for (auto& t : turns.value()) chat.push_back({t.role, t.content});
    prompt = tok.value()->tokenize_chatml(chat);
    if (!prompt.ok()) { std::fprintf(stderr, "error: %s\n", prompt.error().detail.c_str()); return 2; }
  } else {
    prompt = tok.value()->tokenize(prompt_text.value());
  }
  if (!prompt.ok() || prompt.value().empty()) {
    std::fprintf(stderr, "error: the prompt could not be tokenized\n");
    return 2;
  }

#ifdef SIGPIPE  // POSIX only; Windows has no SIGPIPE (a write to a closed socket just fails)
  std::signal(SIGPIPE, SIG_IGN);  // a tail closing mid-write must end the session with an error, not kill us
#endif
  std::fprintf(stderr, "stage head: plan_id=%llu session_id=%llu layers=%u:%u tail=%s prompt_tokens=%zu\n",
               static_cast<unsigned long long>(P.plan_id), static_cast<unsigned long long>(P.session_id),
               mine.value().layer_begin, mine.value().layer_end, sanitize_for_log(P.stages[1].peer_id).c_str(),
               prompt.value().size());
  const LlamaTokenizer& tk = *tok.value();
  auto gen = run_stage_head_session(o, P, identity.value(), verifier, compute.value().get(), prompt.value(),
                                    [&tk](int32_t t) { return tk.is_eog(t); });
  if (!gen.ok()) {
    std::fprintf(stderr, "error: session failed [%s]: %s\n", to_string(gen.error().code), gen.error().detail.c_str());
    return 1;
  }
  std::string text;
  for (int32_t t : gen.value().tokens) text += tk.piece(t);
  // SECURITY: model output is untrusted data; strip terminal control sequences (CWE-150).
  const std::string out = sanitize_model_output(text);
  std::fwrite(out.data(), 1, out.size(), stdout);
  std::fputc('\n', stdout);
  std::fflush(stdout);
  std::fprintf(stderr, "stage head: done tokens=%zu hit_eos=%s remote_steps=%llu\n", gen.value().tokens.size(),
               gen.value().hit_eos ? "true" : "false", static_cast<unsigned long long>(gen.value().remote_steps));
  return 0;
}
