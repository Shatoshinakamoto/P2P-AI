// CLI: p2pnode --config node.json [--once] [--print-capabilities] [--version]. Exit: 0 ok, 1 runtime failure, 2 bad config/usage.
//
// Shutdown (NODE-SPEC section 11): SIGINT and SIGTERM (Windows: Ctrl+C and Ctrl+Break) ask the node to stop. The
// run loop then ends every running job with "unavailable" and waits at most the grace period (5 s). When a job is
// still stuck waiting for Ollama after that, the process exits at once without joining it.
//
// SECURITY: the signal handler only does a lock-free atomic store (async-signal-safe, CWE-479, CWE-364).
#include <algorithm>
#include <chrono>
#include <csignal>
#include <cstdio>
#include <cstdlib>
#include <ctime>
#include <iostream>
#include <thread>
#include "p2p.hpp"

static std::atomic<p2p::Node*> g_node{nullptr};
static void on_signal(int) {
  // SECURITY: only atomic loads and stores here (Node::stop is a std::atomic<bool> store).
  if (auto n = g_node.load()) n->stop();
}

int main(int argc, char** argv) {
  std::string cfg_path;
  bool once = false, caps = false, disc = false;
  for (int i = 1; i < argc; i++) {
    std::string a = argv[i];
    if (a == "--version") { std::cout << "p2pnode-cpp " << p2p::VERSION << "\n"; return 0; }
    else if (a == "--config" && i + 1 < argc) cfg_path = argv[++i];
    else if (a == "--once") once = true;
    else if (a == "--print-capabilities") caps = true;
    else if (a == "--discover") disc = true;
    else { std::cerr << "usage: p2pnode --config <file> [--once] [--print-capabilities] [--discover] [--version]\n"; return 2; }
  }
  if (disc) {
    // Suggest mode only: list, never connect (docs/features/node-discovery.md).
    try {
      p2p::Config cfg = p2p::load_config(cfg_path);
      if (cfg.discovery != "suggest" && cfg.discovery != "auto") { std::cerr << "discovery is off: set \"discovery\": \"suggest\" and \"discovery_directories\" in the config\n"; return 2; }
      std::cout << p2p::discover(cfg, (int64_t)std::time(nullptr), p2p::real_fetch(false)).dump(1) << "\n";
      return 0;
    } catch (const std::exception& e) { std::cerr << "config error: " << e.what() << "\n"; return 2; }
  }
  std::unique_ptr<p2p::Node> node;
  try {
    p2p::Config cfg = p2p::load_config(cfg_path);
    if (cfg.discovery == "auto") {
      // Retry with backoff (5 s doubling to 5 min) until a verified open gateway qualifies; chosen once per start.
      p2p::Fetch fetch = p2p::real_fetch(false);
      int wait = 5;
      for (;;) {
        p2p::Config resolved;
        std::string gid, err;
        double ms = 0;
        err = p2p::resolve_auto(cfg, (int64_t)std::time(nullptr), fetch, resolved, gid, ms);
        if (err.empty()) { std::cerr << "discovery auto: gateway " << gid << " (" << (int)ms << " ms)\n"; cfg = resolved; break; }
        std::cerr << "discovery auto: " << err << "; retrying in " << wait << " s\n";
        std::this_thread::sleep_for(std::chrono::seconds(wait));
        wait = std::min(wait * 2, 300);
      }
    }
    node.reset(new p2p::Node(cfg));
  } catch (const std::exception& e) {
    std::cerr << "config error: " << e.what() << "\n";
    return 2;
  }
  if (caps) { std::cout << node->capabilities().dump(2) << "\n"; return 0; }
  g_node = node.get();
  std::signal(SIGINT, on_signal);
  std::signal(SIGTERM, on_signal);
#ifdef SIGBREAK
  std::signal(SIGBREAK, on_signal);  // Windows Ctrl+Break
#endif
  int code = node->run(once);
  if (!node->drained()) {
    // A job is still blocked inside an Ollama call: joining its thread could take minutes, so exit now
    // (NODE-SPEC 11 step 3). _Exit skips destructors, so flush the output streams first.
    std::cout.flush();
    std::cerr.flush();
    std::fflush(nullptr);
    std::_Exit(code);
  }
  node->wait_jobs();
  g_node = nullptr;
  return code;
}
