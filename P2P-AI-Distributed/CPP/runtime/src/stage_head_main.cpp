// stage_head_main.cpp -- `p2p_stage_head`: run the head stage of a two-stage sharded model with a
// gateway-signed plan, against a `p2p_stage_worker` tail over mTLS.
//
// Purpose: the head-side driver of distributed inference (REQUIREMENTS R-007). It takes the plan the gateway
//   signed (POST /v1/admin/plans, field plan_b64, saved to a file), checks it, loads only the plan's stage-0
//   layers of a pinned GGUF file plus the tokenizer, dials the tail, generates greedily and prints the text.
// Modes: one request (--plan, --prompt-file; the default) or resident (--mode serve): the layers stay loaded and
//   requests arrive on stdin in the serve protocol (stage_head.hpp), so a big model is not reloaded per request.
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
#include <memory>
#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#endif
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
               "         --model MODEL.gguf --model-sha256 HEX [--prompt-format raw|chatml]\n"
               "         one request:  --plan PLAN.b64 --prompt-file PATH|-\n"
               "         resident:     --mode serve [--layers BEGIN:END]   (requests on stdin, docs/commands/p2p-stage-head.md)\n"
               "         [--max-new-tokens N] [--n-ctx N] [--max-model-bytes N] [--threads N] [--backend cpu|vulkan|rocm|cuda|metal] [--gpu-device N]\n"
               "         [--connect-timeout-ms N] [--recv-timeout-ms N] [--send-timeout-ms N]\n"
               "See docs/commands/p2p-stage-head.md.\n");
}

int64_t now_s() {
  return std::chrono::duration_cast<std::chrono::seconds>(std::chrono::system_clock::now().time_since_epoch()).count();
}

// The loaded stage: exactly one layer range of the pinned model, and its tokenizer.
struct Loaded {
  std::unique_ptr<GgmlStageExecutor> compute;
  std::unique_ptr<LlamaTokenizer> tok;
};

// Loads layers [begin, end) and the tokenizer. SECURITY: the file is hashed and must match --model-sha256 (which
// every plan names) and is structurally validated before ggml parses it (CWE-494, CWE-20); bounded size (CWE-770).
Result<Loaded> load_stage(const StageHeadOptions& o, uint32_t begin, uint32_t end) {
  GgmlStageConfig gcfg;
  gcfg.model = o.model_path;
  gcfg.layer_begin = begin;
  gcfg.layer_end = end;
  gcfg.n_ctx = o.n_ctx;
  gcfg.n_threads = o.threads;
  gcfg.backend = o.backend;
  gcfg.gpu_device_index = o.gpu_device;
  gcfg.expected_sha256 = o.model_sha256;
  gcfg.max_model_bytes = o.max_model_bytes;
  auto compute = GgmlStageExecutor::load(gcfg);
  if (!compute.ok()) return Err(compute.error().code, std::string("model load failed: ") + compute.error().detail);
  // Operator-facing record of where the stage runs (no paths or secrets; device names come from the driver).
  std::fprintf(stderr, "stage layers %u:%u on %s (backend %s): weights %llu MiB (%llu MiB of them in host memory), kv cache %llu MiB\n",
               compute.value()->layer_begin(), compute.value()->layer_end(), compute.value()->device_name().c_str(),
               compute.value()->backend_name().c_str(),
               static_cast<unsigned long long>(compute.value()->weight_bytes() >> 20),
               static_cast<unsigned long long>(compute.value()->host_weight_bytes() >> 20),
               static_cast<unsigned long long>(compute.value()->kv_bytes() >> 20));
  // SECURITY-WARNING: the tokenizer opens the path again after the digest check; keep the model directory
  // writable only by its owner so the file cannot be swapped between the two opens (CWE-367).
  auto tok = LlamaTokenizer::load(o.model_path);
  if (!tok.ok()) return Err(tok.error().code, std::string("tokenizer load failed: ") + tok.error().detail);
  Loaded l;
  l.compute = std::move(compute.value());
  l.tok = std::move(tok.value());
  return l;
}

// Raw text, or chat turns rendered as ChatML with the markers inserted by token id (ggml_stage.hpp).
Result<std::vector<int32_t>> tokenize_prompt(const StageHeadOptions& o, const LlamaTokenizer& tok,
                                             const std::string& text) {
  Result<std::vector<int32_t>> prompt = Err(ErrorCode::InvalidArgument, "prompt");
  if (o.chat_prompt) {
    auto turns = parse_chat_prompt(text);
    if (!turns.ok()) return turns.error();
    std::vector<ChatTurn> chat;
    for (auto& t : turns.value()) chat.push_back({t.role, t.content});
    prompt = tok.tokenize_chatml(chat);
  } else {
    prompt = tok.tokenize(text);
  }
  if (!prompt.ok() || prompt.value().empty()) return Err(ErrorCode::InvalidArgument, "the prompt could not be tokenized");
  return prompt;
}

// Reads exactly n bytes from stdin. False on EOF or an error.
bool read_exact(std::string& out, size_t n) {
  out.resize(n);
  size_t got = 0;
  while (got < n) {
    const size_t r = std::fread(&out[got], 1, n - got, stdin);
    if (r == 0) return false;
    got += r;
  }
  return true;
}

// Reads one protocol line (without the newline) of at most kMaxServeLineBytes. 0 = line, 1 = clean EOF before any
// byte, 2 = too long or EOF inside the line. SECURITY: bounded before buffering (CWE-400).
int read_line(std::string& line) {
  line.clear();
  for (;;) {
    const int c = std::fgetc(stdin);
    if (c == EOF) return line.empty() ? 1 : 2;
    if (c == '\n') return 0;
    if (line.size() >= kMaxServeLineBytes) return 2;
    line.push_back(static_cast<char>(c));
  }
}

void write_all(const std::string& s) {
  std::fwrite(s.data(), 1, s.size(), stdout);
  std::fflush(stdout);
}

// --mode serve: keep the layers loaded and answer one request at a time from stdin (stage_head.hpp, serve
// protocol). Every request's plan is authorized exactly like a one-shot plan (pinned gateway key, lifetime, model
// digest, own stage) and must name the loaded layer range; the tail still enforces single use (CWE-294).
int serve(const StageHeadOptions& o, const NodeIdentity& identity, const Ed25519Verifier& verifier) {
#ifdef _WIN32
  // SECURITY: binary mode, so the CRT never rewrites CR/LF inside plan, prompt or answer bytes.
  _setmode(_fileno(stdin), _O_BINARY);
  _setmode(_fileno(stdout), _O_BINARY);
#endif
  Loaded st;
  if (o.serve_preload) {
    auto l = load_stage(o, o.serve_layer_begin, o.serve_layer_end);
    if (!l.ok()) { std::fprintf(stderr, "error: %s\n", l.error().detail.c_str()); return 1; }
    st = std::move(l.value());
    if (!st.compute->is_head() || st.compute->is_tail()) {
      std::fprintf(stderr, "error: --layers must start at 0 and end before the model's last layer\n");
      return 2;
    }
  }
  write_all(serve_ready_line(st.compute ? st.compute->layer_begin() : 0, st.compute ? st.compute->layer_end() : 0));
  std::fprintf(stderr, "stage head: serving requests on stdin\n");
  std::string line, plan_text, prompt_text;
  for (;;) {
    const int lr = read_line(line);
    if (lr == 1) return 0;  // the parent closed stdin: done
    auto req = lr == 0 ? parse_serve_request(line) : Result<ServeRequest>(Err(ErrorCode::InvalidArgument, "line"));
    if (!req.ok()) {
      // SECURITY: a malformed line means the stream is out of step; stop rather than guess (fail closed).
      write_all(serve_err_message(2, "malformed request line"));
      return 2;
    }
    if (!read_exact(plan_text, req.value().plan_bytes) || !read_exact(prompt_text, req.value().prompt_bytes)) {
      std::fprintf(stderr, "error: request ended early\n");
      return 2;
    }
    auto answer_err = [&](int code, const std::string& what) {
      std::fprintf(stderr, "error: %s\n", sanitize_for_log(what).c_str());
      write_all(serve_err_message(code, what));
    };
    auto plan = decode_plan_b64(plan_text);
    if (!plan.ok()) { answer_err(2, std::string("plan refused [") + to_string(plan.error().code) + "]: " + plan.error().detail); continue; }
    const ExecutionPlan& P = plan.value();
    // SECURITY: the head authorizes every plan itself before doing any work for it (CWE-345, NIST AC-3).
    auto mine = authorize_head_plan(P, o, verifier, now_s());
    if (!mine.ok()) { answer_err(2, std::string("plan refused [") + to_string(mine.error().code) + "]: " + mine.error().detail); continue; }
    if (!st.compute) {
      auto l = load_stage(o, mine.value().layer_begin, mine.value().layer_end);
      if (!l.ok()) {
        answer_err(1, l.error().detail);
        return 1;  // nothing is loaded and the cause (file, device, memory) will not go away by itself
      }
      st = std::move(l.value());
    } else if (mine.value().layer_begin != st.compute->layer_begin() || mine.value().layer_end != st.compute->layer_end()) {
      // SECURITY: a plan is only run with exactly the layers it assigns (the tail checks its side too).
      answer_err(2, "plan refused [NotAssigned]: the plan's layer range differs from the loaded layers");
      continue;
    }
    if (st.compute->n_layer() != P.model.layer_count) { answer_err(2, "the model's layer count differs from the plan"); continue; }
    auto prompt = tokenize_prompt(o, *st.tok, prompt_text);
    if (!prompt.ok()) { answer_err(2, prompt.error().detail); continue; }
    std::fprintf(stderr, "stage head: plan_id=%llu session_id=%llu layers=%u:%u tail=%s prompt_tokens=%zu\n",
                 static_cast<unsigned long long>(P.plan_id), static_cast<unsigned long long>(P.session_id),
                 mine.value().layer_begin, mine.value().layer_end, sanitize_for_log(P.stages[1].peer_id).c_str(),
                 prompt.value().size());
    StageHeadOptions run_o = o;
    run_o.max_new_tokens = req.value().max_new_tokens;
    const LlamaTokenizer& tk = *st.tok;
    auto gen = run_stage_head_session(run_o, P, identity, verifier, st.compute.get(), prompt.value(),
                                      [&tk](int32_t t) { return tk.is_eog(t); });
    if (!gen.ok()) { answer_err(1, std::string("session failed [") + to_string(gen.error().code) + "]: " + gen.error().detail); continue; }
    std::string text;
    for (int32_t t : gen.value().tokens) text += tk.piece(t);
    // SECURITY: model output is untrusted data; strip terminal control sequences (CWE-150).
    const std::string out = sanitize_model_output(text);
    write_all(serve_ok_line(out.size(), gen.value().tokens.size(), gen.value().hit_eos, prompt.value().size()) + out);
    std::fprintf(stderr, "stage head: done tokens=%zu hit_eos=%s remote_steps=%llu\n", gen.value().tokens.size(),
                 gen.value().hit_eos ? "true" : "false", static_cast<unsigned long long>(gen.value().remote_steps));
  }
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
#ifdef SIGPIPE  // POSIX only; Windows has no SIGPIPE (a write to a closed socket just fails)
  std::signal(SIGPIPE, SIG_IGN);  // a tail or parent closing mid-write must end with an error, not kill us
#endif
  if (o.serve) return serve(o, identity.value(), verifier);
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

  // Exactly the plan's stage-0 layers, then the tokenizer (load_stage: digest pinned, size bounded).
  auto st = load_stage(o, mine.value().layer_begin, mine.value().layer_end);
  if (!st.ok()) { std::fprintf(stderr, "error: %s\n", st.error().detail.c_str()); return 1; }
  if (st.value().compute->n_layer() != P.model.layer_count) {
    std::fprintf(stderr, "error: the model has %u layers but the plan says %u\n", st.value().compute->n_layer(),
                 P.model.layer_count);
    return 2;
  }
  auto prompt = tokenize_prompt(o, *st.value().tok, prompt_text.value());
  if (!prompt.ok()) { std::fprintf(stderr, "error: %s\n", prompt.error().detail.c_str()); return 2; }

  std::fprintf(stderr, "stage head: plan_id=%llu session_id=%llu layers=%u:%u tail=%s prompt_tokens=%zu\n",
               static_cast<unsigned long long>(P.plan_id), static_cast<unsigned long long>(P.session_id),
               mine.value().layer_begin, mine.value().layer_end, sanitize_for_log(P.stages[1].peer_id).c_str(),
               prompt.value().size());
  const LlamaTokenizer& tk = *st.value().tok;
  auto gen = run_stage_head_session(o, P, identity.value(), verifier, st.value().compute.get(), prompt.value(),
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
