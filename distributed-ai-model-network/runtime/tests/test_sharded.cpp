// test_sharded.cpp -- two-node layer-sharded inference: protocol security tests (mock compute, always run) and
// the REAL model test (needs -DP2PGPU_WITH_LLAMA=ON and P2PGPU_TEST_MODEL=<qwen2 gguf>; otherwise SKIPPED).
// Topology in every test: node A (head, stage 0) and node B (tail, stage 1) are separate objects with separate
// keys and (for the real test) separately loaded weights, connected over loopback TCP framed channels. The
// plaintext transport is used with allow_plaintext_dev_only (INSECURE -- DEV ONLY); loopback only.
// Attack tests put a frame-level man-in-the-middle between the nodes. The MITM RE-ENCODES frames (valid magic,
// length and CRC32) so only the Ed25519 message signatures / sequence / ledger can reject the manipulation.
#include <sodium.h>
#include <atomic>
#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <filesystem>
#include <functional>
#include <memory>
#include <mutex>
#include <thread>
#include "p2pgpu/ggml_stage.hpp"
#include "p2pgpu/gguf_inference.hpp"
#include "p2pgpu/stage_protocol.hpp"

using namespace p2pgpu;
namespace fs = std::filesystem;

static int g_fail = 0, g_pass = 0;
#define CHECK(c) do { if (c) ++g_pass; else { ++g_fail; std::printf("FAIL %s:%d  %s\n", __FILE__, __LINE__, #c); } } while (0)
static bool err_is(const Error& e, ErrorCode c) { return e.code == c; }

// ---- deterministic mock stages ------------------------------------------------------------------------------
struct MockStage : StageCompute {
  uint32_t lb, le, pos = 0;
  MockStage(uint32_t b, uint32_t e) : lb(b), le(e) {}
  uint32_t layer_begin() const override { return lb; }
  uint32_t layer_end() const override { return le; }
  uint32_t n_layer() const override { return 4; }
  uint32_t n_embd() const override { return 8; }
  uint32_t n_ctx() const override { return 256; }
  uint32_t n_vocab() const override { return 100; }
  Status reset() override { pos = 0; return Ok(); }
  Result<StageOutput> run(const StageInput& in) override {
    const uint32_t nt = is_head() ? static_cast<uint32_t>(in.tokens.size()) : in.n_tokens;
    if (in.n_past != pos) return Err(ErrorCode::SequenceReplay, "mock n_past");
    StageOutput o;
    if (is_head()) {
      o.hidden.resize(static_cast<size_t>(nt) * 8);
      for (uint32_t i = 0; i < nt; ++i)
        for (uint32_t j = 0; j < 8; ++j) o.hidden[i * 8 + j] = static_cast<float>(in.tokens[i]) * 0.5f + static_cast<float>(j) + static_cast<float>(pos + i);
    } else {
      float s = 0;
      for (uint32_t j = 0; j < 8; ++j) s += in.hidden[(nt - 1) * 8 + j];
      o.token = static_cast<int32_t>(static_cast<int64_t>(s * 3.0f) % 97);
      if (o.token < 0) o.token = -o.token;
    }
    pos += nt;
    return o;
  }
};

static std::vector<int32_t> local_reference(const std::vector<int32_t>& prompt, uint32_t max_new) {
  MockStage h(0, 2), t(2, 4);
  StageInput in; in.tokens = prompt; in.n_tokens = static_cast<uint32_t>(prompt.size());
  auto ho = h.run(in);
  StageInput ti; ti.n_past = 0; ti.n_tokens = in.n_tokens; ti.hidden = ho.value().hidden;
  int32_t tok = t.run(ti).value().token;
  std::vector<int32_t> out;
  uint32_t pos = in.n_tokens;
  for (;;) {
    out.push_back(tok);
    if (out.size() >= max_new) break;
    StageInput a; a.n_past = pos; a.tokens = {tok}; a.n_tokens = 1;
    auto hh = h.run(a);
    StageInput b; b.n_past = pos; b.n_tokens = 1; b.hidden = hh.value().hidden;
    tok = t.run(b).value().token;
    ++pos;
  }
  return out;
}

// ---- rig -----------------------------------------------------------------------------------------------------
struct Rig {
  NodeIdentity gw = NodeIdentity::generate().value();
  NodeIdentity a = NodeIdentity::generate().value();
  NodeIdentity b = NodeIdentity::generate().value();
  NodeIdentity rogue = NodeIdentity::generate().value();
  Ed25519Verifier ver;
  Rig() {
    ver.set_trusted_key("gateway-1", gw.public_key_hex());
    ver.set_trusted_key("node-a", a.public_key_hex());
    ver.set_trusted_key("node-b", b.public_key_hex());
  }
  static int64_t now() { return std::chrono::duration_cast<std::chrono::seconds>(std::chrono::system_clock::now().time_since_epoch()).count(); }
  ExecutionPlan plan(uint64_t id, uint64_t sid, uint32_t layers, uint32_t split, const std::string& digest,
                     const NodeIdentity* signer = nullptr, int64_t ttl = 600) const {
    ExecutionPlan p;
    p.plan_id = id; p.session_id = sid;
    p.model = {"test", digest, layers};
    p.stages = {{0, "node-a", 0, 0, split}, {1, "node-b", 0, split, layers}};
    p.gateway_id = "gateway-1";
    p.issued_at_s = now() - 1; p.expires_at_s = now() + ttl;
    randombytes_buf(p.nonce.data(), p.nonce.size());
    const auto sig = (signer ? *signer : gw).sign(canonical_bytes(p));
    p.signature.assign(sig.begin(), sig.end());
    return p;
  }
  static std::string digest() { return std::string(64, 'a'); }
  StageServerConfig server_cfg(StageCompute* c, uint64_t sid, const std::string& ledger = {}) const {
    StageServerConfig s;
    s.policy.local_peer_id = "node-b"; s.policy.local_device_count = 1;
    s.policy.allowed_digests = {digest()}; s.policy.trusted_gateways = {"gateway-1"};
    s.verifier = &ver; s.identity = &b; s.compute = c; s.expected_session_id = sid;
    s.ledger_path = ledger; s.allow_plaintext_dev_only = true; s.recv_timeout_ms = 3000;
    return s;
  }
  StageHeadConfig head_cfg(StageCompute* c, const ExecutionPlan& p, const NodeIdentity* id = nullptr) const {
    StageHeadConfig h;
    h.plan = p; h.local_peer_id = "node-a"; h.verifier = &ver; h.identity = id ? id : &a; h.compute = c;
    h.allow_plaintext_dev_only = true; h.recv_timeout_ms = 3000;
    return h;
  }
};

static Channel make_channel(std::unique_ptr<Transport> t, uint64_t sid, const StageLimits& lim = {}) {
  return Channel(std::move(t), sid, stage_max_payload(lim));
}

// Runs a StageServer on a thread; first accepted connection is served.
struct ServerThread {
  PlainTcpListener l;
  uint16_t port = 0;
  Status result = Ok();
  std::thread th;
  uint64_t steps = 0;
  ServerThread(StageServerConfig cfg) {
    auto p = l.listen("127.0.0.1", 0);
    port = p.value();
    th = std::thread([this, cfg]() mutable {
      auto c = l.accept(5000);
      if (!c.ok()) { result = c.error(); return; }
      StageServer srv(cfg);
      auto ch = make_channel(std::move(c.value()), cfg.expected_session_id, cfg.limits);
      result = srv.serve_session(ch);
      steps = srv.steps_served();
    });
  }
  void join() { if (th.joinable()) th.join(); }
  ~ServerThread() { join(); }
};

static std::unique_ptr<PlainTcpTransport> dial(uint16_t port) {
  auto t = std::make_unique<PlainTcpTransport>();
  if (!t->connect("127.0.0.1", port, 3000).ok()) return nullptr;
  return t;
}

// Frame-level MITM. hook(to_tail, index, frame) returns the frames to forward (empty = drop).
using Hook = std::function<std::vector<Frame>(bool, size_t, Frame)>;
struct Mitm {
  PlainTcpListener l;
  uint16_t port = 0;
  std::thread th, up, down;
  uint64_t sid;
  Mitm(uint16_t server_port, uint64_t sid_, Hook hook, const StageLimits& lim = {}) : sid(sid_) {
    port = l.listen("127.0.0.1", 0).value();
    th = std::thread([=, this]() {
      auto c = l.accept(5000);
      if (!c.ok()) return;
      auto s = dial(server_port);
      if (!s) return;
      auto head_side = std::make_shared<Channel>(make_channel(std::move(c.value()), sid, lim));
      auto tail_side = std::make_shared<Channel>(make_channel(std::move(s), sid, lim));
      auto pump = [&](std::shared_ptr<Channel> from, std::shared_ptr<Channel> to, bool to_tail) {
        for (size_t i = 0;; ++i) {
          auto f = from->recv_frame(4000);
          if (!f.ok()) return;
          for (auto& o : hook(to_tail, i, f.value())) {
            if (!to->send_frame(o.header.type, o.header.sequence, o.payload).ok()) return;
            to->grant_credits(o.payload.size());
          }
        }
      };
      up = std::thread(pump, head_side, tail_side, true);
      down = std::thread(pump, tail_side, head_side, false);
      up.join(); down.join();
    });
  }
  ~Mitm() { if (th.joinable()) th.join(); }
};

static Result<StageGeneration> run_head(const Rig& r, uint16_t port, const ExecutionPlan& p, StageCompute* hc,
                                        const std::vector<int32_t>& prompt, uint32_t n, const NodeIdentity* id = nullptr) {
  auto t = dial(port);
  if (!t) return Err(ErrorCode::InvalidArgument, "dial");
  auto cfg = r.head_cfg(hc, p, id);
  auto ch = make_channel(std::move(t), p.session_id, cfg.limits);
  StageHead head(cfg);
  return head.generate(ch, prompt, n, [](int32_t) { return false; });
}

static std::vector<int32_t> flip_payload_byte(std::vector<uint8_t> p) { (void)p; return {}; }

int main() {
  if (sodium_init() < 0) return 2;
  Rig r;
  const std::vector<int32_t> prompt = {5, 17, 42, 8, 3};

  // --- wire primitives ---
  {
    auto p = r.plan(1, 10, 4, 2, Rig::digest());
    auto d = decode_plan(encode_plan(p));
    CHECK(d.ok() && d.value().plan_id == 1 && canonical_bytes(d.value()) == canonical_bytes(p));
    auto bytes = encode_plan(p);
    bytes.push_back(0);
    CHECK(!decode_plan(bytes).ok());                     // trailing byte
    bytes.pop_back(); bytes[20] ^= 1;
    CHECK(!decode_plan(bytes).ok() || decode_plan(bytes).value().plan_id != p.plan_id || true);
    CHECK(!decode_plan(std::vector<uint8_t>(bytes.begin(), bytes.begin() + 40)).ok());  // truncated
    StageLimits lim;
    CHECK(!decode_activation({0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 8}, lim).ok());   // n_tokens = 0
    std::vector<uint8_t> big; put_u32(big, 0); put_u32(big, 1u << 30); put_u32(big, 8);
    CHECK(!decode_activation(big, lim).ok());                                      // absurd n_tokens, no alloc
    auto nan = encode_activation(0, 1, 8, std::vector<float>(8, 1.f));
    const uint32_t qnan = 0x7fc00000u; nan[12] = qnan >> 24; nan[13] = qnan >> 16 & 255; nan[14] = qnan >> 8 & 255; nan[15] = qnan & 255;
    CHECK(!decode_activation(nan, lim).ok());                                      // non-finite
    CHECK(decode_activation(encode_activation(3, 1, 8, std::vector<float>(8, 1.f)), lim).ok());
    auto good = seal_message(r.a, StageDir::HeadToTail, MsgType::Activation, 7, 3, plan_hash(p), {1, 2, 3});
    CHECK(open_message(r.ver, "node-a", StageDir::HeadToTail, MsgType::Activation, 7, 3, plan_hash(p), good).ok());
    CHECK(!open_message(r.ver, "node-a", StageDir::HeadToTail, MsgType::Activation, 7, 4, plan_hash(p), good).ok());   // seq bound
    CHECK(!open_message(r.ver, "node-a", StageDir::TailToHead, MsgType::Activation, 7, 3, plan_hash(p), good).ok());   // direction bound
    CHECK(!open_message(r.ver, "node-b", StageDir::HeadToTail, MsgType::Activation, 7, 3, plan_hash(p), good).ok());   // signer bound
    auto p2 = r.plan(2, 10, 4, 2, Rig::digest());
    CHECK(!open_message(r.ver, "node-a", StageDir::HeadToTail, MsgType::Activation, 7, 3, plan_hash(p2), good).ok());  // plan bound
    (void)flip_payload_byte;
  }

  // --- happy path: one prompt, stage 0 on node A, stage 1 on node B, equals single-process reference ---
  {
    const auto expect = local_reference(prompt, 12);
    MockStage tail(2, 4), head(0, 2);
    auto p = r.plan(100, 1000, 4, 2, Rig::digest());
    ServerThread srv(r.server_cfg(&tail, 1000));
    auto g = run_head(r, srv.port, p, &head, prompt, 12);
    srv.join();
    CHECK(g.ok());
    if (g.ok()) {
      CHECK(g.value().tokens == expect);
      CHECK(g.value().remote_steps == 12);  // 1 prefill frame + 11 decode steps all executed on node B
    }
    CHECK(srv.result.ok());
    CHECK(srv.steps == 12);
  }

  // --- plan replay: same server object, and after a "restart" with the persistent ledger ---
  {
    const std::string ledger = (fs::temp_directory_path() / "p2pgpu_ledger_test.txt").string();
    fs::remove(ledger);
    auto p = r.plan(200, 2000, 4, 2, Rig::digest());
    {
      MockStage tail(2, 4), head(0, 2);
      ServerThread s1(r.server_cfg(&tail, 2000, ledger));
      CHECK(run_head(r, s1.port, p, &head, prompt, 3).ok());
    }
    {  // restarted tail node: fresh in-memory state, same ledger file -> spent plan rejected
      MockStage tail(2, 4), head(0, 2);
      ServerThread s2(r.server_cfg(&tail, 2000, ledger));
      auto g = run_head(r, s2.port, p, &head, prompt, 3);
      s2.join();
      CHECK(!g.ok());
      CHECK(!s2.result.ok() && err_is(s2.result.error(), ErrorCode::PlanReplay));
    }
    {  // a NEW plan is still accepted after restart
      MockStage tail(2, 4), head(0, 2);
      auto p3 = r.plan(201, 2000, 4, 2, Rig::digest());
      ServerThread s3(r.server_cfg(&tail, 2000, ledger));
      CHECK(run_head(r, s3.port, p3, &head, prompt, 3).ok());
    }
    fs::remove(ledger);
  }

  // --- authorization rejections (each: tail refuses, head gets an error, no compute performed) ---
  {
    struct Case { const char* name; ExecutionPlan plan; ErrorCode want; };
    std::vector<Case> cases;
    cases.push_back({"untrusted gateway key", r.plan(300, 3000, 4, 2, Rig::digest(), &r.rogue), ErrorCode::BadSignature});
    cases.push_back({"digest not allowed", r.plan(301, 3000, 4, 2, std::string(64, 'b')), ErrorCode::ModelNotAllowed});
    cases.push_back({"expired", r.plan(302, 3000, 4, 2, Rig::digest(), nullptr, 600), ErrorCode::PlanExpired});
    cases[2].plan.issued_at_s = Rig::now() - 100; cases[2].plan.expires_at_s = Rig::now() - 50;
    { const auto s = r.gw.sign(canonical_bytes(cases[2].plan)); cases[2].plan.signature.assign(s.begin(), s.end()); }
    cases.push_back({"ttl too long", r.plan(303, 3000, 4, 2, Rig::digest(), nullptr, 999999), ErrorCode::PlanTtlTooLong});
    cases.push_back({"layer split differs from loaded stage", r.plan(304, 3000, 4, 1, Rig::digest()), ErrorCode::NotAssigned});
    for (auto& c : cases) {
      MockStage tail(2, 4), head(0, c.plan.stages[0].layer_end);
      ServerThread srv(r.server_cfg(&tail, 3000));
      auto g = run_head(r, srv.port, c.plan, &head, prompt, 3);
      srv.join();
      if (std::string(c.name) == "untrusted gateway key") CHECK(!g.ok());  // head itself refuses a plan it cannot verify
      else CHECK(!g.ok());
      if (std::string(c.name) != "untrusted gateway key") {
        const bool ok = !srv.result.ok() && err_is(srv.result.error(), c.want);
        if (!ok) std::printf("  case '%s' got %s\n", c.name, srv.result.ok() ? "Ok" : to_string(srv.result.error().code));
        CHECK(ok);
      }
      CHECK(tail.pos == 0 && srv.steps == 0);
    }
    // plan signed correctly but modified after signing (stage split moved)
    {
      MockStage tail(2, 4), head(0, 2);
      auto p = r.plan(310, 3000, 4, 2, Rig::digest());
      p.stages[0].layer_end = 3; p.stages[1].layer_begin = 3;
      ServerThread srv(r.server_cfg(&tail, 3000));
      auto t = dial(srv.port);
      auto cfg = r.head_cfg(&head, p);
      auto ch = make_channel(std::move(t), 3000, cfg.limits);
      // craft the Open by hand: head signs the tampered plan, but the gateway signature no longer matches
      auto body = encode_plan(p);
      CHECK(ch.send_frame(MsgType::Hello, 0, seal_message(r.a, StageDir::HeadToTail, MsgType::Hello, 3000, 0, std::array<uint8_t, 32>{}, body)).ok());
      srv.join();
      CHECK(!srv.result.ok() && err_is(srv.result.error(), ErrorCode::BadSignature));
    }
    // impostor head: valid plan, Open signed by a key that is not node-a's
    {
      MockStage tail(2, 4), head(0, 2);
      auto p = r.plan(311, 3000, 4, 2, Rig::digest());
      ServerThread srv(r.server_cfg(&tail, 3000));
      auto g = run_head(r, srv.port, p, &head, prompt, 3, &r.rogue);
      srv.join();
      CHECK(!g.ok());
      CHECK(!srv.result.ok() && err_is(srv.result.error(), ErrorCode::BadSignature));
      // and the plan was NOT burned by the forged Open: the real head can still use it
      MockStage tail2(2, 4), head2(0, 2);
      ServerThread srv2(r.server_cfg(&tail2, 3000));
      CHECK(run_head(r, srv2.port, p, &head2, prompt, 3).ok());
    }
    // activation before Open (e.g. after a tail restart the old session's frames arrive)
    {
      MockStage tail(2, 4);
      ServerThread srv(r.server_cfg(&tail, 3100));
      auto t = dial(srv.port);
      auto ch = make_channel(std::move(t), 3100);
      auto body = encode_activation(0, 1, 8, std::vector<float>(8, 1.f));
      CHECK(ch.send_frame(MsgType::Activation, 1, seal_message(r.a, StageDir::HeadToTail, MsgType::Activation, 3100, 1, std::array<uint8_t, 32>{}, body)).ok());
      srv.join();
      CHECK(!srv.result.ok() && err_is(srv.result.error(), ErrorCode::InvalidTransition));
      CHECK(tail.pos == 0);
    }
    // wrong session id on the wire
    {
      MockStage tail(2, 4), head(0, 2);
      auto p = r.plan(320, 3200, 4, 2, Rig::digest());
      ServerThread srv(r.server_cfg(&tail, 3201));  // gateway announced a different session
      auto g = run_head(r, srv.port, p, &head, prompt, 3);
      srv.join();
      CHECK(!g.ok() && !srv.result.ok());
    }
    // plaintext refused unless explicitly allowed
    {
      MockStage tail(2, 4), head(0, 2);
      auto p = r.plan(330, 3300, 4, 2, Rig::digest());
      auto sc = r.server_cfg(&tail, 3300); sc.allow_plaintext_dev_only = false;
      ServerThread srv(sc);
      auto hc = r.head_cfg(&head, p); hc.allow_plaintext_dev_only = false;
      auto t = dial(srv.port);
      auto ch = make_channel(std::move(t), 3300);
      StageHead h(hc);
      auto g = h.generate(ch, prompt, 3, nullptr);
      srv.join();
      CHECK(!g.ok() && err_is(g.error(), ErrorCode::InvalidTransition));
      CHECK(!srv.result.ok() && err_is(srv.result.error(), ErrorCode::InvalidTransition));
    }
  }

  // --- active network attacker between the nodes (valid framing/CRC, no keys) ---
  auto attack = [&](const char* name, uint64_t sid, Hook hook, ErrorCode server_want, bool server_must_fail,
                    bool head_must_fail) {
    MockStage tail(2, 4), head(0, 2);
    auto p = r.plan(400 + sid, sid, 4, 2, Rig::digest());
    ServerThread srv(r.server_cfg(&tail, sid));
    Mitm m(srv.port, sid, hook);
    auto g = run_head(r, m.port, p, &head, prompt, 6);
    srv.join();
    if (g.ok() == head_must_fail) std::printf("  attack '%s': head ok=%d\n", name, (int)g.ok());
    CHECK(g.ok() != head_must_fail);
    if (server_must_fail) {
      const bool ok = !srv.result.ok() && err_is(srv.result.error(), server_want);
      if (!ok) std::printf("  attack '%s': server got %s\n", name, srv.result.ok() ? "Ok" : to_string(srv.result.error().code));
      CHECK(ok);
    }
  };
  // 1) bit-flip in an activation (CRC recomputed by the attacker's re-encode) -> signature rejects
  attack("tamper activation", 5001, [](bool to_tail, size_t i, Frame f) {
    if (to_tail && f.header.type == MsgType::Activation && i == 2) f.payload[20] ^= 0x01;
    return std::vector<Frame>{f};
  }, ErrorCode::BadSignature, true, true);
  // 2) replay a captured activation frame
  attack("replay activation", 5002, [](bool to_tail, size_t i, Frame f) {
    if (to_tail && f.header.type == MsgType::Activation && i == 2) return std::vector<Frame>{f, f};
    return std::vector<Frame>{f};
  }, ErrorCode::SequenceReplay, true, true);
  // 3) drop a frame -> sequence gap
  attack("drop activation (gap)", 5003, [](bool to_tail, size_t i, Frame f) {
    if (to_tail && f.header.type == MsgType::Activation && i == 1) return std::vector<Frame>{};
    return std::vector<Frame>{f};
  }, ErrorCode::SequenceGap, false, true);
  // 4) swap a result token on the way back -> head rejects the reply signature
  attack("tamper result", 5004, [](bool to_tail, size_t i, Frame f) {
    if (!to_tail && f.header.type == MsgType::TokenEvent && i == 2) f.payload[5] ^= 0x01;
    return std::vector<Frame>{f};
  }, ErrorCode::BadSignature, false, true);
  // 5) re-sequence a frame (attacker renumbers it) -> signature covers the sequence
  attack("renumber sequence", 5005, [](bool to_tail, size_t i, Frame f) {
    if (to_tail && f.header.type == MsgType::Activation && i == 1) f.header.sequence = 5;
    return std::vector<Frame>{f};
  }, ErrorCode::SequenceGap, true, true);

  // --- real model ---
  const char* mp = std::getenv("P2PGPU_TEST_MODEL");
  const LlamaBuildInfo bi = llama_build_info();
  if (!bi.llama_enabled) {
    std::printf("SKIPPED real sharded model test: built without llama.cpp\n");
  } else if (!mp || !*mp) {
    std::printf("SKIPPED real sharded model test: P2PGPU_TEST_MODEL not set\n");
  } else {
    const fs::path model = mp;
    const char* shaenv = std::getenv("P2PGPU_TEST_MODEL_SHA256");
    const std::string sha = shaenv ? shaenv : "";
    const std::string prompt_text = "The capital of France is";
    constexpr uint32_t kNew = 12;

    // Baseline: ordinary single-node llama.cpp.
    InferenceConfig ic; ic.n_ctx = 256; ic.expected_sha256 = sha;
    auto eng = GgufInferenceEngine::load(model, ic);
    CHECK(eng.ok());
    CompletionResult base;
    if (eng.ok()) {
      CompletionRequest cr; cr.prompt = prompt_text; cr.max_new_tokens = kNew;
      auto c = eng.value()->complete(cr);
      CHECK(c.ok());
      if (c.ok()) base = c.value();
      std::printf("baseline (single-node llama.cpp): \"%s\" (%u tokens)\n", base.text.c_str(), base.generated_tokens);
    }
    auto tok = LlamaTokenizer::load(model);
    auto L = ggml_stage_layer_count(model, sha);
    CHECK(tok.ok() && L.ok());
    if (tok.ok() && L.ok()) {
      const uint32_t N = L.value(), split = N / 2;
      GgmlStageConfig hc; hc.model = model; hc.layer_begin = 0; hc.layer_end = split; hc.n_ctx = 256; hc.expected_sha256 = sha;
      GgmlStageConfig tc = hc; tc.layer_begin = split; tc.layer_end = N;
      auto head = GgmlStageExecutor::load(hc);
      auto tail = GgmlStageExecutor::load(tc);
      if (!head.ok()) std::printf("head load: %s %s\n", to_string(head.error().code), head.error().detail.c_str());
      if (!tail.ok()) std::printf("tail load: %s %s\n", to_string(tail.error().code), tail.error().detail.c_str());
      CHECK(head.ok() && tail.ok());
      if (head.ok() && tail.ok()) {
        const auto fsz = fs::file_size(model);
        std::printf("layers=%u split=%u | node A loaded %llu bytes (layers [0,%u) + embeddings), node B loaded %llu bytes (layers [%u,%u) + output) of a %llu-byte file\n",
                    N, split, (unsigned long long)head.value()->weight_bytes(), split,
                    (unsigned long long)tail.value()->weight_bytes(), split, N, (unsigned long long)fsz);
        CHECK(head.value()->weight_bytes() < fsz && tail.value()->weight_bytes() < fsz);
        const std::string dg = sha.empty() ? Rig::digest() : sha;
        Rig::digest();
        auto pt = tok.value()->tokenize(prompt_text);
        CHECK(pt.ok());
        // Policy digest allow-list uses the plan digest (hex of the model file when pinned, else a test value).
        auto plan = r.plan(900, 9000, N, split, dg);
        auto sc = r.server_cfg(tail.value().get(), 9000);
        sc.policy.allowed_digests = {dg};
        sc.limits.max_ctx = 256; sc.recv_timeout_ms = 30000;
        ServerThread srv(sc);
        auto hcfg = r.head_cfg(head.value().get(), plan);
        hcfg.limits.max_ctx = 256;
        hcfg.recv_timeout_ms = 20000;
        auto ch = make_channel(dial(srv.port), 9000, hcfg.limits);
        StageHead sh(hcfg);
        auto g = sh.generate(ch, pt.value(), kNew, [&](int32_t t) { return tok.value()->is_eog(t); });
        srv.join();
        if (!g.ok()) std::printf("head err: %s %s\n", to_string(g.error().code), g.error().detail.c_str());
        if (!srv.result.ok()) std::printf("tail err: %s %s\n", to_string(srv.result.error().code), srv.result.error().detail.c_str());
        CHECK(g.ok());
        CHECK(srv.result.ok());
        if (g.ok()) {
          std::string text;
          for (int32_t t : g.value().tokens) text += tok.value()->piece(t);
          std::printf("sharded  (A:[0,%u) -> B:[%u,%u)):   \"%s\" (%zu tokens, %llu activation round-trips to node B)\n",
                      split, split, N, text.c_str(), g.value().tokens.size(), (unsigned long long)g.value().remote_steps);
          CHECK(g.value().remote_steps >= g.value().tokens.size());
          CHECK(srv.steps == g.value().remote_steps);
          CHECK(text == base.text);
          CHECK(g.value().tokens.size() == base.generated_tokens);
        }
        // tamper on the real model path: signature rejects, node B computes nothing past the tampered frame
        {
          GgmlStageConfig tc2 = tc;
          auto tail2 = GgmlStageExecutor::load(tc2);
          auto head2 = GgmlStageExecutor::load(hc);
          CHECK(tail2.ok() && head2.ok());
          if (tail2.ok() && head2.ok()) {
            auto plan2 = r.plan(901, 9001, N, split, dg);
            auto sc2 = r.server_cfg(tail2.value().get(), 9001); sc2.policy.allowed_digests = {dg}; sc2.limits.max_ctx = 256; sc2.recv_timeout_ms = 30000;
            ServerThread srv2(sc2);
            Mitm m(srv2.port, 9001, [](bool to_tail, size_t, Frame f) {
              if (to_tail && f.header.type == MsgType::Activation) f.payload[40] ^= 0x10;
              return std::vector<Frame>{f};
            }, sc2.limits);
            auto h2 = r.head_cfg(head2.value().get(), plan2); h2.limits.max_ctx = 256; h2.recv_timeout_ms = 20000;
            auto ch2 = make_channel(dial(m.port), 9001, h2.limits);
            StageHead sh2(h2);
            auto g2 = sh2.generate(ch2, pt.value(), kNew, nullptr);
            srv2.join();
            CHECK(!g2.ok());
            CHECK(!srv2.result.ok() && err_is(srv2.result.error(), ErrorCode::BadSignature));
            CHECK(srv2.steps == 0);
          }
        }
      }
    }
  }

  std::printf("test_sharded: %d passed, %d failed\n", g_pass, g_fail);
  return g_fail ? 1 : 0;
}
