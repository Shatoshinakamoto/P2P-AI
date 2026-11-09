// Tests for the ollama_url policy (NODE-SPEC 10.1, SSRF defence CWE-918), driven by spec/vectors.json.
#include <fstream>
#include <sstream>
#include "../src/p2p.hpp"
#include "test.hpp"

using namespace p2p;

static json policy_vectors() {
  std::ifstream f(VECTORS_PATH, std::ios::binary);
  CHECK(f.good());
  std::stringstream ss;
  ss << f.rdbuf();
  return json::parse(ss.str())["ollama_url"];
}

TEST(ollama_url_vectors) {
  json v = policy_vectors();
  CHECK(v["urls"].size() > 0);
  for (auto& c : v["urls"]) {
    bool ok = true;
    try {
      check_ollama_url(c["url"].get<std::string>(), c["allow_remote"].get<bool>());
    } catch (const std::runtime_error&) {
      ok = false;
    }
    if (ok != (c["expect"] == "ok")) throw std::runtime_error("ollama_url vector failed: " + c["url"].get<std::string>());
  }
}

TEST(ollama_address_vectors) {
  json v = policy_vectors();
  CHECK(v["addresses"].size() > 0);
  for (auto& c : v["addresses"]) {
    bool got = ollama_address_allowed(c["ip"].get<std::string>(), c["scheme"].get<std::string>(), c["allow_remote"].get<bool>());
    if (got != (c["expect"] == "allow")) throw std::runtime_error("address vector failed: " + c.dump());
  }
}

TEST(ollama_resolve_allowed) {
  CHECK_EQ(resolve_allowed("127.0.0.1", 11434, "http", false), std::string("127.0.0.1"));
  bool refused = false;
  try { resolve_allowed("169.254.169.254", 80, "http", true); } catch (const std::runtime_error&) { refused = true; }
  CHECK(refused);
}
