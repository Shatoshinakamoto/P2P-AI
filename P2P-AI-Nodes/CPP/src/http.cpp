// HTTP client over cpp-httplib (plain HTTP). SECURITY: response size cap (CWE-770), timeouts, no redirects followed.
#include <httplib.h>
#include "p2p.hpp"

namespace p2p {
namespace {
constexpr size_t MAX_RESPONSE = 64u << 20;
}

struct HttpClient::Impl {
  httplib::Client c;
  Impl(const std::string& base, int t) : c(base) {
    c.set_connection_timeout(t, 0);
    c.set_read_timeout(t, 0);
    c.set_write_timeout(t, 0);
    c.set_keep_alive(false);
  }
};

HttpClient::HttpClient(const std::string& base, int t) : impl_(new Impl(base, t)) {}
HttpClient::~HttpClient() = default;

static std::string err_text(httplib::Error e) { return httplib::to_string(e); }

json HttpClient::call(const std::string& method, const std::string& path, const json* body, const std::string& bearer) {
  httplib::Headers h;
  if (!bearer.empty()) h.emplace("Authorization", "Bearer " + bearer);
  httplib::Result r(nullptr, httplib::Error::Unknown);
  if (method == "GET") r = impl_->c.Get(path, h);
  else r = impl_->c.Post(path, h, body ? dumps(*body) : "{}", "application/json");
  if (!r) throw HttpErr(0, err_text(r.error()));
  if (r->status < 200 || r->status >= 300) throw HttpErr(r->status, "http status");
  if (r->body.size() > MAX_RESPONSE) throw HttpErr(0, "response too large");
  if (r->body.find_first_not_of(" \t\r\n") == std::string::npos) return json::object();
  json j = json::parse(r->body, nullptr, false);
  if (j.is_discarded()) throw HttpErr(0, "bad json");
  return j;
}

void HttpClient::stream(const std::string& path, const json& body, const std::function<bool(const json&)>& f) {
  httplib::Request req;
  req.method = "POST";
  req.path = path;
  req.set_header("Content-Type", "application/json");
  req.body = dumps(body);
  int status = 0;
  std::string buf;
  size_t total = 0;
  bool stopped = false, bad = false;
  req.response_handler = [&](const httplib::Response& r) { status = r.status; return true; };
  req.content_receiver = [&](const char* d, size_t n, uint64_t, uint64_t) {
    if (status < 200 || status >= 300) return true;
    total += n;
    if (total > MAX_RESPONSE) { bad = true; return false; }
    buf.append(d, n);
    size_t p;
    while ((p = buf.find('\n')) != std::string::npos) {
      std::string line = buf.substr(0, p);
      buf.erase(0, p + 1);
      if (line.find_first_not_of(" \t\r") == std::string::npos) continue;
      json j = json::parse(line, nullptr, false);
      if (j.is_discarded()) { bad = true; return false; }
      if (!f(j)) { stopped = true; return false; }
    }
    return true;
  };
  auto r = impl_->c.send(req);
  if (stopped) return;
  if (bad) throw HttpErr(0, "bad stream");
  if (!r) throw HttpErr(0, err_text(r.error()));
  if (status < 200 || status >= 300) throw HttpErr(status, "http status");
  if (buf.find_first_not_of(" \t\r\n") != std::string::npos) {
    json j = json::parse(buf, nullptr, false);
    if (!j.is_discarded()) f(j);
  }
}
}  // namespace p2p
