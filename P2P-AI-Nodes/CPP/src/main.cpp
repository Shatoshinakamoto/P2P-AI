// CLI: p2pnode --config node.json [--once] [--print-capabilities] [--version]. Exit: 0 ok, 1 runtime failure, 2 bad config/usage.
#include <csignal>
#include <iostream>
#include "p2p.hpp"

static std::atomic<p2p::Node*> g_node{nullptr};
static void on_signal(int) {
  if (auto n = g_node.load()) n->stop();
}

int main(int argc, char** argv) {
  std::string cfg_path;
  bool once = false, caps = false;
  for (int i = 1; i < argc; i++) {
    std::string a = argv[i];
    if (a == "--version") { std::cout << "p2pnode-cpp " << p2p::VERSION << "\n"; return 0; }
    else if (a == "--config" && i + 1 < argc) cfg_path = argv[++i];
    else if (a == "--once") once = true;
    else if (a == "--print-capabilities") caps = true;
    else { std::cerr << "usage: p2pnode --config <file> [--once] [--print-capabilities] [--version]\n"; return 2; }
  }
  std::unique_ptr<p2p::Node> node;
  try {
    node.reset(new p2p::Node(p2p::load_config(cfg_path)));
  } catch (const std::exception& e) {
    std::cerr << "config error: " << e.what() << "\n";
    return 2;
  }
  if (caps) { std::cout << node->capabilities().dump(2) << "\n"; return 0; }
  g_node = node.get();
  std::signal(SIGINT, on_signal);
  std::signal(SIGTERM, on_signal);
  int code = node->run(once);
  node->wait_jobs();
  g_node = nullptr;
  return code;
}
