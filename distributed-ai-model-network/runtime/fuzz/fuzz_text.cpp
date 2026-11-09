// fuzz_text.cpp -- fuzz target for the text inputs of the stage binaries: plan_b64 files (decode_plan_b64),
// trust files (load_trust_file), the command lines of p2p_stage_head and p2p_stage_worker, the two output
// filters (sanitize_model_output, sanitize_for_log), and the SPIFFE ID in a peer certificate's URI SAN
// (parse_spiffe_peer_id).
//
// Purpose: these are operator and peer supplied text. The first input byte picks the target; the rest is the
//   text. Command lines are split on NUL bytes into separate arguments.
// Invariants checked:
//   * no crash or sanitizer report for any input;
//   * a plan that decodes from base64 re-encodes to a plan that decodes again;
//   * a trust file that loads has at most 4096 keys;
//   * a command line that parses has the documented ranges (ports, ids, digests, layer ranges, limits), so no
//     unchecked value reaches the binaries;
//   * sanitize_model_output only removes bytes and leaves no C0 control (except newline and tab) and no DEL;
//     sanitize_for_log leaves only printable ASCII and at most 128 bytes (CWE-117, CWE-150);
//   * an accepted SPIFFE ID is exactly spiffe://<valid trust domain>/peer/<valid peer id>, and one accepted
//     with a pinned trust domain is in that domain and gives the same id as without the pin (CWE-295).
// Inputs / trust boundary: the trust file is written to a private mkstemp file (mode 0644, as the loader
//   requires that group and others cannot write it) and removed at exit.
// Security: CWE-20, CWE-117, CWE-150, CWE-190, CWE-400. See fuzz_harness.hpp.
// Dependencies: p2pgpu_runtime built with mTLS on a POSIX host (stage_head.cpp, stage_worker.cpp).
#include <sys/stat.h>
#include <unistd.h>

#include <cctype>
#include <filesystem>
#include <string>

#include "fuzz_harness.hpp"
#include "p2pgpu/cli_args.hpp"
#include "p2pgpu/spiffe_id.hpp"
#include "p2pgpu/stage_head.hpp"
#include "p2pgpu/stage_worker.hpp"

using namespace p2pgpu;

namespace {

struct Scratch {
  std::string path;
  Scratch() {
    std::string tmpl = (std::filesystem::temp_directory_path() / "p2pgpu-fuzz-trust-XXXXXX").string();
    std::vector<char> buf(tmpl.begin(), tmpl.end());
    buf.push_back('\0');
    const int fd = ::mkstemp(buf.data());  // SECURITY: owner-only, unpredictable name (CWE-377)
    if (fd < 0) std::abort();
    ::close(fd);
    path = buf.data();
  }
  ~Scratch() { ::unlink(path.c_str()); }
};

Scratch& scratch() {
  static Scratch s;
  return s;
}

std::vector<std::string> split_args(const std::string& s) {
  std::vector<std::string> out;
  std::string cur;
  for (char c : s) {
    if (c == '\0') {
      out.push_back(cur);
      cur.clear();
    } else {
      cur.push_back(c);
    }
  }
  if (!cur.empty()) out.push_back(cur);
  return out;
}

bool lower_hex64(const std::string& s) {
  if (s.size() != 64) return false;
  for (char c : s)
    if (!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'))) return false;
  return true;
}

}  // namespace

extern "C" int LLVMFuzzerTestOneInput(const uint8_t* data, size_t size) {
  if (size == 0 || size > 128 * 1024) return 0;
  const std::string text(reinterpret_cast<const char*>(data) + 1, size - 1);
  switch (data[0] % 7) {
    case 0: {
      auto p = decode_plan_b64(text);
      if (p.ok()) FUZZ_CHECK(decode_plan(encode_plan(p.value())).ok());
      break;
    }
    case 1: {
      const auto& path = scratch().path;
      {
        FILE* f = std::fopen(path.c_str(), "wb");
        if (!f) std::abort();
        std::fwrite(text.data(), 1, text.size(), f);
        std::fclose(f);
        ::chmod(path.c_str(), 0644);
      }
      Ed25519Verifier v;
      auto n = load_trust_file(path, v);
      if (n.ok()) FUZZ_CHECK(n.value() >= 1 && n.value() <= 4096);
      break;
    }
    case 2: {
      auto o = parse_stage_head_args(split_args(text));
      if (!o.ok()) break;
      const auto& h = o.value();
      FUZZ_CHECK(cli::valid_ipv4(h.connect_host) && h.connect_port >= 1);
      FUZZ_CHECK(valid_spiffe_peer_id(h.peer_id) && !h.trusted_gateways.empty());
      FUZZ_CHECK(h.trust_domain.empty() || valid_trust_domain(h.trust_domain));
      for (const auto& g : h.trusted_gateways) FUZZ_CHECK(cli::valid_id(g));
      FUZZ_CHECK(lower_hex64(h.model_sha256));
      FUZZ_CHECK(h.max_new_tokens >= 1 && h.max_new_tokens <= 4096);
      FUZZ_CHECK(h.n_ctx >= 16 && h.n_ctx <= 32768);
      FUZZ_CHECK(!h.prompt_path.empty() && !h.plan_path.empty() && !h.model_path.empty());
      break;
    }
    case 3: {
      auto o = parse_stage_worker_args(split_args(text));
      if (!o.ok()) break;
      const auto& w = o.value();
      FUZZ_CHECK(cli::valid_ipv4(w.bind_host) && w.port >= 1);
      FUZZ_CHECK(valid_spiffe_peer_id(w.peer_id) && !w.trusted_gateways.empty());
      FUZZ_CHECK(w.trust_domain.empty() || valid_trust_domain(w.trust_domain));
      FUZZ_CHECK(lower_hex64(w.model_sha256));
      FUZZ_CHECK(w.allowed_digests.size() == 1 && *w.allowed_digests.begin() == w.model_sha256);
      FUZZ_CHECK(w.layer_begin < w.layer_end && w.layer_end <= 4096);
      FUZZ_CHECK(w.n_ctx >= 16 && w.n_ctx <= 32768 && !w.ledger_path.empty());
      break;
    }
    case 4: {
      const std::string out = sanitize_model_output(text);
      FUZZ_CHECK(out.size() <= text.size());
      for (unsigned char c : out) FUZZ_CHECK(!((c < 0x20 && c != '\n' && c != '\t') || c == 0x7f));
      break;
    }
    case 5: {
      const std::string out = sanitize_for_log(text);
      FUZZ_CHECK(out.size() <= 128);
      for (unsigned char c : out) FUZZ_CHECK(c >= 0x20 && c <= 0x7e);
      break;
    }
    default: {
      // The URI SAN bytes of a peer certificate (attacker-chosen, under a CA the operator trusts).
      auto any = parse_spiffe_peer_id(text, "");
      auto pinned = parse_spiffe_peer_id(text, "p2p-ai.test");
      if (any.ok()) {
        const std::string& id = any.value();
        FUZZ_CHECK(valid_spiffe_peer_id(id) && text.size() <= kMaxSpiffeUriBytes);
        const std::string head = "spiffe://", tail = "/peer/" + id;
        FUZZ_CHECK(text.size() > head.size() + tail.size());
        const std::string td = text.substr(head.size(), text.size() - head.size() - tail.size());
        FUZZ_CHECK(valid_trust_domain(td) && text == head + td + tail);
        FUZZ_CHECK(pinned.ok() == (td == "p2p-ai.test"));
        if (pinned.ok()) FUZZ_CHECK(pinned.value() == id);
      } else {
        FUZZ_CHECK(!pinned.ok());  // pinning a trust domain never accepts more
        // Errors are fixed printable messages, so no peer byte reaches a log through them (CWE-117).
        FUZZ_CHECK(!any.error().detail.empty() && any.error().detail.size() <= 80);
        for (unsigned char c : any.error().detail) FUZZ_CHECK(c >= 0x20 && c <= 0x7e);
      }
      break;
    }
  }
  return 0;
}

std::vector<std::vector<uint8_t>> p2pgpu_fuzz_seeds() {
  auto mk = [](uint8_t sel, const std::string& s) {
    std::vector<uint8_t> v{sel};
    v.insert(v.end(), s.begin(), s.end());
    return v;
  };
  auto args = [](std::initializer_list<const char*> a) {
    std::string s;
    for (const char* x : a) {
      s += x;
      s.push_back('\0');
    }
    return s;
  };
  // A real plan in base64, as the gateway returns it.
  ExecutionPlan p;
  p.plan_id = 1;
  p.session_id = 2;
  p.model.name = "m";
  p.model.digest = std::string(64, 'b');
  p.model.layer_count = 8;
  p.gateway_id = "gw-1";
  p.issued_at_s = 1;
  p.expires_at_s = 601;
  p.stages = {{0, "node-a", 0, 0, 4}, {1, "node-b", 0, 4, 8}};
  p.signature.assign(64, 1);
  const auto enc = encode_plan(p);
  static const char* tbl = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  std::string b64;
  for (size_t i = 0; i < enc.size(); i += 3) {
    const uint32_t v = (uint32_t(enc[i]) << 16) | (i + 1 < enc.size() ? uint32_t(enc[i + 1]) << 8 : 0) |
                       (i + 2 < enc.size() ? uint32_t(enc[i + 2]) : 0);
    b64 += tbl[(v >> 18) & 63];
    b64 += tbl[(v >> 12) & 63];
    b64 += i + 1 < enc.size() ? tbl[(v >> 6) & 63] : '=';
    b64 += i + 2 < enc.size() ? tbl[v & 63] : '=';
  }
  const std::string digest(64, 'a');
  return {
      mk(0, b64 + "\n"),
      mk(1, "# gateway\ngw-1 " + std::string(64, 'c') + "\nnode-b\t" + std::string(64, 'd') + "\r\n"),
      mk(2, args({"--connect", "10.0.0.2:7400", "--ca", "ca.pem", "--cert", "a.pem", "--key", "a.key", "--peer-id",
                  "node-a", "--identity-seed", "s.hex", "--trust", "t.txt", "--trusted-gateway", "gw-1", "--plan",
                  "p.b64", "--model", "m.gguf", "--model-sha256", digest.c_str(), "--prompt-file", "-"})),
      mk(3, args({"--listen", "0.0.0.0:7400", "--ca", "ca.pem", "--cert", "b.pem", "--key", "b.key", "--peer-id",
                  "node-b", "--identity-seed", "s.hex", "--trust", "t.txt", "--trusted-gateway", "gw-1", "--model",
                  "m.gguf", "--model-sha256", digest.c_str(), "--layers", "12:24", "--ledger", "l"})),
      mk(4, "Paris\x1b[31m is\x07 red\n\tok\x7f caf\xc3\xa9"),
      mk(5, "node-a\nevent=session_ok\x01 caf\xc3\xa9"),
      mk(6, "spiffe://p2p-ai.test/peer/node-a"),
      mk(6, "spiffe://other.test/peer/Node_1.b-2"),
      mk(6, std::string("spiffe://p2p-ai.test/peer/node-a\0x", 34)),
      mk(6, "spiffe://p2p-ai.test/peer/a/b?c#d"),
      mk(2, args({"--connect", "10.0.0.2:7400", "--ca", "ca.pem", "--cert", "a.pem", "--key", "a.key", "--peer-id",
                  "node-a", "--trust-domain", "p2p-ai.test", "--identity-seed", "s.hex", "--trust", "t.txt",
                  "--trusted-gateway", "gw-1", "--plan", "p.b64", "--model", "m.gguf", "--model-sha256",
                  digest.c_str(), "--prompt-file", "-"})),
  };
}
