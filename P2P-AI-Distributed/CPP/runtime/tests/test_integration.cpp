// test_integration.cpp -- integration tests: GGUF v3 parse/fuzz, GGUF-driven 2-stage CPU
// pipeline, checkpoint recovery, handshake + negotiation, adaptive compression, TCP loopback,
// metrics. Complements test_runtime.cpp. Built via CMake; run with ctest.
#include <atomic>
#include <chrono>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <thread>

#include "p2pgpu/compression.hpp"
#include "p2pgpu/control_plane.hpp"
#include "p2pgpu/gguf_cpu_backend.hpp"
#include "p2pgpu/metrics.hpp"
#include "p2pgpu/stage_runner.hpp"
#include "p2pgpu/tcp_channel.hpp"

using namespace p2pgpu;

namespace {
int g_pass = 0, g_fail = 0;
#define CHECK(c) do { if (c) ++g_pass; else { ++g_fail; std::printf("FAIL %s:%d  %s\n", __FILE__, __LINE__, #c); } } while (0)

// ---- GGUF v3 fixture builder ----
struct Buf {
  std::vector<uint8_t> b;
  template <class T> void n(T v) { uint8_t t[sizeof(T)]; std::memcpy(t, &v, sizeof(T)); b.insert(b.end(), t, t + sizeof(T)); }
  void s(const std::string& x) { n<uint64_t>(x.size()); b.insert(b.end(), x.begin(), x.end()); }
};

constexpr uint32_t kD = 8, kLayers = 4;

std::vector<uint8_t> make_gguf(uint64_t fake_tensor_count = 0, bool trunc_data = false) {
  Buf h;
  h.n<uint32_t>(0x46554747); h.n<uint32_t>(3);
  struct T { std::string name; std::vector<uint64_t> dims; std::vector<float> data; };
  std::vector<T> ts;
  uint32_t seed = 12345;
  auto rnd = [&] { seed = seed * 1664525u + 1013904223u; return (static_cast<float>(seed >> 8) / 16777216.0f - 0.5f) * 0.6f; };
  for (uint32_t l = 0; l < kLayers; ++l) {
    T nrm{"blk." + std::to_string(l) + ".attn_norm.weight", {kD}, {}};
    for (uint32_t i = 0; i < kD; ++i) nrm.data.push_back(1.0f + rnd() * 0.2f);
    T w{"blk." + std::to_string(l) + ".ffn_up.weight", {kD, kD}, {}};
    for (uint32_t i = 0; i < kD * kD; ++i) w.data.push_back(rnd());
    ts.push_back(nrm); ts.push_back(w);
  }
  h.n<uint64_t>(fake_tensor_count ? fake_tensor_count : ts.size());
  h.n<uint64_t>(3);
  h.s("general.architecture"); h.n<uint32_t>(8); h.s("llama");
  h.s("llama.block_count"); h.n<uint32_t>(4); h.n<uint32_t>(kLayers);
  h.s("llama.embedding_length"); h.n<uint32_t>(4); h.n<uint32_t>(kD);
  uint64_t off = 0;
  for (auto& t : ts) {
    h.s(t.name); h.n<uint32_t>(static_cast<uint32_t>(t.dims.size()));
    for (auto d : t.dims) h.n<uint64_t>(d);
    h.n<uint32_t>(0); h.n<uint64_t>(off);
    off += (t.data.size() * 4 + 31) / 32 * 32;
  }
  while (h.b.size() % 32) h.b.push_back(0);
  for (auto& t : ts) {
    for (float f : t.data) h.n<float>(f);
    while (h.b.size() % 32) h.b.push_back(0);
  }
  if (trunc_data) h.b.resize(h.b.size() - 64);
  return h.b;
}

std::filesystem::path write_tmp(const std::string& name, const std::vector<uint8_t>& d) {
  auto p = std::filesystem::temp_directory_path() / name;
  std::ofstream o(p, std::ios::binary);
  o.write(reinterpret_cast<const char*>(d.data()), static_cast<std::streamsize>(d.size()));
  return p;
}

Activation make_act(uint32_t tokens) {
  Activation a; a.desc = {DType::F32, {tokens, kD}}; a.data.resize(tokens * kD * 4);
  for (uint32_t i = 0; i < tokens * kD; ++i) { float v = 0.1f * static_cast<float>(i % 7) - 0.3f; std::memcpy(a.data.data() + i * 4, &v, 4); }
  return a;
}

void test_gguf_parse() {
  auto p = write_tmp("p2pgpu_fixture.gguf", make_gguf());
  auto g = GGUFFile::open(p);
  CHECK(g.ok());
  CHECK(g.value().parse().ok());
  CHECK(g.value().metadata().architecture == "llama");
  CHECK(g.value().metadata().layer_count == kLayers);
  CHECK(g.value().metadata().embedding_length == kD);
  CHECK(g.value().tensors().size() == kLayers * 2);
  const auto* t = g.value().find_tensor("blk.3.ffn_up.weight");
  CHECK(t != nullptr && t->byte_size == kD * kD * 4);
  CHECK(t && g.value().read_tensor(*t).ok());
}

void test_gguf_malicious() {
  auto expect_fail = [](const std::vector<uint8_t>& d, const char* n) {
    auto p = write_tmp(n, d);
    auto g = GGUFFile::open(p);
    bool failed = !g.ok() || !g.value().parse().ok();
    CHECK(failed);
  };
  auto good = make_gguf();
  auto bad_magic = good; bad_magic[0] = 'X';
  expect_fail(bad_magic, "p2p_bad_magic.gguf");
  auto bad_ver = good; bad_ver[4] = 2;
  expect_fail(bad_ver, "p2p_bad_ver.gguf");
  expect_fail(make_gguf(1ull << 40), "p2p_many_tensors.gguf");
  // SECURITY: a header that claims the most tensors the cap allows (1 << 20) on a file a few hundred bytes long
  // must be refused before the parser reserves memory for that many entries (about 80 MiB), not after
  // (CWE-770, CWE-789; found by the fuzz_gguf allocation guard). The detail pins the early check, because the
  // later per-tensor reads would also fail with Truncated, just after the allocation.
  {
    auto p = write_tmp("p2p_count_vs_size.gguf", make_gguf(1ull << 20));
    auto g = GGUFFile::open(p);
    CHECK(g.ok());
    if (g.ok()) {
      auto s = g.value().parse();
      CHECK(!s.ok() && s.error().code == ErrorCode::Truncated &&
            s.error().detail.find("larger than the file") != std::string::npos);
    }
  }
  expect_fail(make_gguf(0, true), "p2p_trunc_data.gguf");
  expect_fail(std::vector<uint8_t>(good.begin(), good.begin() + 40), "p2p_trunc_hdr.gguf");
  // Every prefix of the header region must fail cleanly (no crash / OOB).
  for (size_t n = 0; n < 600; n += 7) {
    auto p = write_tmp("p2p_prefix.gguf", std::vector<uint8_t>(good.begin(), good.begin() + static_cast<std::ptrdiff_t>(n)));
    auto g = GGUFFile::open(p);
    if (g.ok()) CHECK(!g.value().parse().ok());
  }
}

void test_two_stage_pipeline_and_recovery() {
  auto p = write_tmp("p2pgpu_pipe.gguf", make_gguf());
  GgufCpuBackend full, b0, b1;
  CHECK(full.load_model(p).ok() && b0.load_model(p).ok() && b1.load_model(p).ok());
  CHECK(full.load_stage(0, kLayers).ok());
  Activation in = make_act(3);
  auto expect = full.forward(in);
  CHECK(expect.ok());

  Metrics m;
  StageRunner r0(b0, 9), r1(b1, 9);
  r0.set_metrics(&m); r1.set_metrics(&m);
  StageAssignment a0{}, a1{};
  a0.layer_begin = 0; a0.layer_end = 2; a1.layer_begin = 2; a1.layer_end = kLayers;
  CHECK(r0.prepare(a0).ok() && r1.prepare(a1).ok());
  auto f0 = encode_frame(MsgType::Activation, 9, 0, encode_activation(in).value());
  auto mid = r0.handle(f0.value());
  CHECK(mid.ok());
  auto out = r1.handle(mid.value());
  CHECK(out.ok());
  auto fin = decode_activation(decode_frame(out.value()).value().payload);
  CHECK(fin.ok() && fin.value().data == expect.value().data);  // bit-exact vs single stage

  // Failure of stage 1: checkpoint -> new runner -> resume -> continue with seq 1.
  auto cp_bytes = encode_checkpoint(r1.checkpoint());
  auto cp = decode_checkpoint(cp_bytes);
  CHECK(cp.ok() && cp.value().next_in_seq == 1 && cp.value().completed_frames == 1);
  auto tampered = cp_bytes; tampered[10] ^= 1;
  CHECK(!decode_checkpoint(tampered).ok());

  GgufCpuBackend b1b; CHECK(b1b.load_model(p).ok());
  StageRunner r1b(b1b, 9); r1b.set_metrics(&m);
  CHECK(r1b.resume(a1, cp.value()).ok());
  CHECK(!r1b.handle(mid.value()).ok());  // replay of seq 0 must be rejected
  auto f1 = encode_frame(MsgType::Activation, 9, 1, encode_activation(in).value());
  auto mid2 = r0.handle(f1.value());
  CHECK(mid2.ok());
  auto out2 = r1b.handle(mid2.value());
  CHECK(out2.ok());
  auto fin2 = decode_activation(decode_frame(out2.value()).value().payload);
  CHECK(fin2.ok() && fin2.value().data == expect.value().data);
  CHECK(r1b.checkpoint().next_in_seq == 2);
  CHECK(r1b.finish().ok());
  StageAssignment wrong = a1; wrong.layer_begin = 1;
  GgufCpuBackend b1c; CHECK(b1c.load_model(p).ok());
  StageRunner r1c(b1c, 9);
  CHECK(!r1c.resume(wrong, cp.value()).ok());  // mismatched checkpoint rejected
  CHECK(m.counter("session_recovered") == 1 && m.counter("frames_rejected") >= 1);
  CHECK(m.render().find("p2pgpu_forward_us_count") != std::string::npos);
}

void test_handshake() {
  std::array<uint8_t, 32> seed{}; seed[0] = 7;
  auto id = NodeIdentity::from_seed(seed);
  CHECK(id.ok());
  Hello h; h.node_id = "peer-a.1"; h.public_key = id.value().public_key();
  h.compression_mask = kCompNone | kCompLz4 | kCompZstd; h.tier = 4; h.vram_bytes = 24ull << 30; h.cpu_threads = 16;
  h.min_version = 1; h.max_version = 3;
  for (size_t i = 0; i < h.nonce.size(); ++i) h.nonce[i] = static_cast<uint8_t>(i);
  auto h2 = decode_hello(encode(h));
  CHECK(h2.ok() && h2.value().node_id == "peer-a.1" && h2.value().tier == 4);

  auto ch = make_challenge(h2.value(), 1, 2, kCompNone | kCompLz4);
  CHECK(ch.ok() && ch.value().selected_version == 2 && ch.value().compression == kCompLz4);
  auto ch2 = decode_challenge(encode(ch.value()));
  CHECK(ch2.ok());

  ResourcePolicy pol; pol.max_vram_bytes = 16ull << 30; pol.max_cpu_percent = 50;
  auto reg = make_register(id.value(), h2.value(), ch2.value(), pol);
  CHECK(reg.ok());
  auto reg2 = decode_register(encode(reg.value()));
  CHECK(reg2.ok());

  Ed25519Verifier trust;
  CHECK(!verify_register(h2.value(), ch2.value(), reg2.value(), trust).ok());  // unknown node
  CHECK(trust.set_trusted_key("peer-a.1", id.value().public_key_hex()).ok());
  CHECK(verify_register(h2.value(), ch2.value(), reg2.value(), trust).ok());
  // Tamper: policy escalation, fresh challenge (replay), wrong node id.
  auto esc = reg2.value(); esc.policy.max_cpu_percent = 100;
  CHECK(!verify_register(h2.value(), ch2.value(), esc, trust).ok());
  auto ch3 = make_challenge(h2.value(), 1, 2, kCompNone);
  CHECK(!verify_register(h2.value(), ch3.value(), reg2.value(), trust).ok());
  auto hx = h2.value(); hx.node_id = "peer-b";
  CHECK(!verify_register(hx, ch2.value(), reg2.value(), trust).ok());

  CHECK(negotiate_version(1, 1, 2, 3).error().code == ErrorCode::UnsupportedVersion);
  CHECK(negotiate_version(1, 5, 3, 9).value() == 5);
  auto bad = encode(h); bad.push_back(0);
  CHECK(!decode_hello(bad).ok());  // trailing bytes rejected
  auto bad_id = h; bad_id.node_id = "bad id!";
  CHECK(!decode_hello(encode(bad_id)).ok());
  ResourcePolicy invalid; invalid.max_cpu_percent = 0;
  CHECK(!validate_policy(invalid).ok());
  RegisterAck ack; ack.accepted = true; ack.heartbeat_interval_ms = 5000; ack.peer_session = 42;
  auto ack2 = decode_register_ack(encode(ack));
  CHECK(ack2.ok() && ack2.value().peer_session == 42);
  for (size_t n = 0; n < encode(h).size(); ++n) {  // truncation never crashes / succeeds
    auto e = encode(h); e.resize(n);
    CHECK(!decode_hello(e).ok());
  }
}

void test_compression_adaptive() {
  CompressionEngine e;
  CompressionConfig cfg;
  std::string text; for (int i = 0; i < 400; ++i) text += "the quick brown fox jumps over the lazy dog. ";
  std::vector<uint8_t> in(text.begin(), text.end());
  CompressionEngine::LinkHint slow{10000, 80};
  auto c = e.compress_adaptive(in.data(), in.size(), slow, cfg);
  CHECK(c.ok() && c.value().algorithm == CompressionAlgorithm::ZSTD);
  CHECK(c.ok() && c.value().compressed_size < in.size() / 4);
  auto d = e.decompress(c.value().data, cfg);
  CHECK(d.ok() && d.value().data == in);
  CompressionEngine::LinkHint lan{1000000, 1};
  auto c2 = e.compress_adaptive(in.data(), in.size(), lan, cfg);
  CHECK(c2.ok() && c2.value().algorithm == CompressionAlgorithm::LZ4);
  auto d2 = e.decompress(c2.value().data, cfg);
  CHECK(d2.ok() && d2.value().data == in);
  std::vector<uint8_t> rnd(8192); uint32_t s = 99;
  for (auto& b : rnd) { s = s * 1664525u + 1013904223u; b = static_cast<uint8_t>(s >> 24); }
  auto c3 = e.compress_adaptive(rnd.data(), rnd.size(), slow, cfg);
  CHECK(c3.ok() && c3.value().algorithm == CompressionAlgorithm::NONE);  // incompressible skipped
  // Bomb: valid zstd of 1 MiB zeros with a 64 KiB cap must be rejected.
  std::vector<uint8_t> zeros(1 << 20, 0);
  CompressionConfig big; big.min_compress_bytes = 0;
  auto zc = e.compress(zeros.data(), zeros.size(), CompressionAlgorithm::ZSTD, big);
  CHECK(zc.ok());
  CompressionConfig small; small.max_decompressed_bytes = 64 * 1024;
  CHECK(!e.decompress(zc.value().data, small).ok());
  CHECK(!e.decompress(std::vector<uint8_t>{9, 1, 2, 3}, cfg).ok());  // unknown tag
}

void test_tcp_loopback() {
  PlainTcpListener l;
  auto port = l.listen("127.0.0.1", 0);
  CHECK(port.ok());
  if (!port.ok()) return;
  std::atomic<bool> got{false};
  std::vector<uint8_t> payload(100000);
  for (size_t i = 0; i < payload.size(); ++i) payload[i] = static_cast<uint8_t>(i * 31);
  std::thread srv([&] {
    auto c = l.accept(5000);
    if (!c.ok()) return;
    Channel ch(std::move(c.value()), 5);
    auto f = ch.recv_frame(5000);
    if (f.ok() && f.value().payload == payload && f.value().header.sequence == 0) got = true;
    (void)ch.send_frame(MsgType::Heartbeat, 0, {1, 2, 3});
  });
  auto t = std::make_unique<PlainTcpTransport>();
  CHECK(t->connect("127.0.0.1", port.value(), 3000).ok());
  Channel cl(std::move(t), 5);
  CHECK(cl.send_frame(MsgType::Activation, 0, payload).ok());
  auto reply = cl.recv_frame(5000);
  CHECK(reply.ok() && reply.value().header.type == MsgType::Heartbeat);
  srv.join();
  CHECK(got.load());
  CHECK(!cl.transport_encrypted());
}

void test_tcp_garbage_rejected() {
  PlainTcpListener l;
  auto port = l.listen("127.0.0.1", 0);
  CHECK(port.ok());
  if (!port.ok()) return;
  std::thread cli([&] {
    PlainTcpTransport t;
    if (t.connect("127.0.0.1", port.value(), 3000).ok()) {
      std::vector<uint8_t> junk(64, 0xAB);
      (void)t.send(junk.data(), junk.size());
    }
  });
  auto c = l.accept(5000);
  CHECK(c.ok());
  if (c.ok()) {
    Channel ch(std::move(c.value()), 5);
    auto f = ch.recv_frame(2000);
    CHECK(!f.ok());  // fail closed: bad magic is fatal, no resync
  }
  cli.join();
}

// SECURITY (CWE-400): a peer that accepts the connection but never reads must not block the
// sender past its deadline. 64 MiB is far more than the loopback socket buffers can absorb.
void test_tcp_send_deadline() {
  PlainTcpListener l;
  auto port = l.listen("127.0.0.1", 0);
  CHECK(port.ok());
  if (!port.ok()) return;
  std::atomic<bool> done{false};
  std::thread srv([&] {
    auto c = l.accept(5000);  // accept, then never read
    while (!done.load()) std::this_thread::sleep_for(std::chrono::milliseconds(10));
  });
  PlainTcpTransport t;
  CHECK(t.connect("127.0.0.1", port.value(), 3000).ok());
  std::vector<uint8_t> big(64u << 20, 0x5A);
  const auto t0 = std::chrono::steady_clock::now();
  auto s = t.send(big.data(), big.size(), 300);
  const auto ms = std::chrono::duration_cast<std::chrono::milliseconds>(std::chrono::steady_clock::now() - t0).count();
  CHECK(!s.ok() && s.error().code == ErrorCode::Truncated);
  CHECK(ms < 3000);
  // The transport is closed after a timeout: a half-written frame is never resumed.
  CHECK(!t.send(big.data(), 1, 300).ok());
  done = true;
  srv.join();
}

void test_metrics() {
  Metrics m;
  m.inc("x"); m.inc("x", 4);
  m.observe_us("lat", 50); m.observe_us("lat", 2000000);
  CHECK(m.counter("x") == 5 && m.hist_count("lat") == 2);
  CHECK(m.render().find("p2pgpu_x_total 5") != std::string::npos);
}

}  // namespace

int main() {
  std::setvbuf(stdout, nullptr, _IONBF, 0);
  std::printf("start\n");
  test_gguf_parse(); test_gguf_malicious(); test_two_stage_pipeline_and_recovery();
  test_handshake(); test_compression_adaptive(); test_tcp_loopback();
  test_tcp_garbage_rejected(); test_tcp_send_deadline(); test_metrics();
  std::printf("%s: %d checks passed, %d failed\n", g_fail ? "FAIL" : "PASS", g_pass, g_fail);
  return g_fail ? 1 : 0;
}
