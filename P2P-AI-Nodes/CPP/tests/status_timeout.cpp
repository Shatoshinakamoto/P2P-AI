// Tests of the bounded Ollama status reads (src/ollama.cpp Ollama::status_read, NODE-SPEC 2 "Heartbeats while busy"):
// /api/tags and /api/ps run on the heartbeat loop and before a job is acknowledged, so a busy backend may hold them up
// for at most StatusBounds::timeout_ms, after which the last good answer (at most stale_ms old) is used; with nothing
// usable cached a read gets cold_ms. Same cases as the Python node's tests/test_status_timeout.py, the TypeScript
// node's test/status_timeout.test.ts and the Rust node's tests/status_timeout.rs.
// Security: bounded waits (CWE-400); a stale answer is only the node's own earlier reading and expires; a read time-out
// does not open the breaker, while a dead backend still fails fast (fail closed, NIST SI-17).
// Dependencies: cpp-httplib (already the node's HTTP library) for the loopback backend.
#include <httplib.h>
#include <atomic>
#include <chrono>
#include <string>
#include <thread>
#include "../src/p2p.hpp"
#include "test.hpp"

using namespace p2p;

namespace {
using ms = std::chrono::milliseconds;

// A loopback backend whose every answer waits `delay_ms` (in 10 ms steps, so stop() does not wait long).
struct SlowBackend {
  httplib::Server s;
  std::thread th;
  std::atomic<int> delay_ms{0};
  std::atomic<bool> stopping{false};
  std::string url;
  SlowBackend() {
    s.Get(R"(/.*)", [this](const httplib::Request&, httplib::Response& r) {
      auto end = std::chrono::steady_clock::now() + ms(delay_ms.load());
      while (!stopping && std::chrono::steady_clock::now() < end) std::this_thread::sleep_for(ms(10));
      r.set_content(R"({"models":[{"name":"m:1b","model":"m:1b","digest":")" + std::string(64, 'A') +
                        R"(","size":10,"size_vram":5}],"version":"x"})",
                    "application/json");
    });
    int port = s.bind_to_any_port("127.0.0.1");
    if (port <= 0) throw std::runtime_error("cannot bind a loopback port");
    url = "http://127.0.0.1:" + std::to_string(port);
    th = std::thread([this] { s.listen_after_bind(); });
    s.wait_until_ready();
  }
  void stop() {
    stopping = true;
    s.stop();
    if (th.joinable()) th.join();
  }
  ~SlowBackend() { stop(); }
};

// Shortened bounds, the same as the other nodes' tests.
StatusBounds short_bounds() { return StatusBounds{300, 1000, 1500, 2000}; }

long since(std::chrono::steady_clock::time_point t0) {
  return (long)std::chrono::duration_cast<ms>(std::chrono::steady_clock::now() - t0).count();
}

// The first model's field, copied out of the returned vector (CHECK_EQ binds a reference, which must not point into
// a temporary that is gone by the time it is compared).
std::string first_tag(Ollama& o) { return o.tags().at(0).name; }
std::string first_ps_name(Ollama& o) { return o.ps().at(0).name; }
std::string first_ps_digest(Ollama& o) { return o.ps().at(0).digest; }

std::string err_of(const std::function<void()>& f) {
  try { f(); } catch (const std::exception& e) { return e.what(); }
  return "";
}
}  // namespace

TEST(status_slow_read_returns_last_good_answer_fast) {
  SlowBackend b;
  Ollama o(b.url, false, short_bounds());
  CHECK_EQ(first_tag(o), std::string("m:1b"));
  CHECK_EQ(first_ps_digest(o), std::string(64, 'a'));
  b.delay_ms = 2000;  // busy now: every status read would take 2 s
  auto t0 = std::chrono::steady_clock::now();
  CHECK_EQ(first_tag(o), std::string("m:1b"));
  CHECK_EQ(first_ps_name(o), std::string("m:1b"));
  CHECK(since(t0) < 1500);  // a slow backend did not hold the status reads up
  CHECK(!o.down());         // a read time-out did not open the breaker
}

TEST(status_retry_window_uses_cache_without_new_wait) {
  SlowBackend b;
  Ollama o(b.url, false, short_bounds());
  o.ps();
  b.delay_ms = 2000;
  o.ps();  // times out once (300 ms)
  auto t0 = std::chrono::steady_clock::now();
  o.ps();
  CHECK(since(t0) < 150);  // no new wait inside the retry window
}

TEST(status_stale_answer_expires) {
  SlowBackend b;
  Ollama o(b.url, false, short_bounds());
  o.ps();
  b.delay_ms = 3000;
  std::this_thread::sleep_for(ms(1600));  // past stale_ms
  CHECK_EQ(err_of([&] { o.ps(); }), std::string(READ_TIMEOUT));
}

TEST(status_cold_read_gets_longer_bound) {
  SlowBackend b;
  Ollama o(b.url, false, short_bounds());
  b.delay_ms = 600;  // longer than timeout_ms, shorter than cold_ms
  CHECK_EQ(first_tag(o), std::string("m:1b"));  // the first read was not cut at the short bound
  b.delay_ms = 1500;  // longer than the cold bound too
  Ollama o2(b.url, false, short_bounds());
  auto t0 = std::chrono::steady_clock::now();
  CHECK_EQ(err_of([&] { o2.ps(); }), std::string(READ_TIMEOUT));
  CHECK(since(t0) < 1400);  // the cold read was bounded
  CHECK(!o2.down());
}

TEST(status_gone_backend_fails_fast_and_is_not_hidden) {
  auto b = std::make_unique<SlowBackend>();
  std::string url = b->url;
  Ollama o(url, false, short_bounds());
  o.ps();
  b.reset();  // nothing listens any more: the connect is refused
  CHECK(!err_of([&] { o.ps(); }).empty());
  CHECK(o.down());  // a refused connect opened the breaker
  CHECK(!err_of([&] { o.tags(); }).empty());
}
