// activity.cpp - the node's activity list (NODE-SPEC section 9.1): the last commands the gateway sent this node and how
// each ended, for the volunteer's desktop app. C++ port of the Go node's activity.go; every language runs the shared
// cases in spec/vectors.json "activity" (tests/unit.cpp).
//
// What it keeps, per command: arrival time (unix seconds), the command type, and only metadata: the workspace id for
// workspace_* and archive_*, the tool and its "path" argument for workspace_tool, the model name for load_model; then
// the outcome (ok, refused, failed, forwarded), the error code when not ok and the milliseconds to the result.
//
// Inputs / trust boundaries: commands are signed by the trusted gateway, but tool paths and model names were written
// by a model or a gateway operator, so they are untrusted text (and may hold any bytes nlohmann::json accepted).
//
// SECURITY controls: metadata only (CWE-200, CWE-532); strings decoded as UTF-8 with invalid bytes dropped, so the
// JSON answer never fails to encode, then cut to a fixed number of code points and stripped of Cc and Cf characters
// (CWE-117); a bounded ring and waiting set (CWE-400, CWE-770); one mutex, no I/O under it (CWE-362).
//
// Dependencies: nlohmann::json (already used by the node) and the standard library.
#include <cctype>
#include <ctime>
#include <limits>
#include "p2p.hpp"

namespace p2p {
namespace {
const size_t PATH_CAP = 256;

// Unicode general category Cf (format), as fixed ranges: soft hyphen, Arabic and Syriac marks, bidi controls,
// zero-width characters, word joiner and invisible operators, BOM, interlinear annotations, tag characters.
bool is_format(uint32_t c) {
  return c == 0x00AD || (c >= 0x0600 && c <= 0x0605) || c == 0x061C || c == 0x06DD || c == 0x070F ||
         (c >= 0x0890 && c <= 0x0891) || c == 0x08E2 || c == 0x180E || (c >= 0x200B && c <= 0x200F) ||
         (c >= 0x202A && c <= 0x202E) || (c >= 0x2060 && c <= 0x2064) || (c >= 0x2066 && c <= 0x206F) || c == 0xFEFF ||
         (c >= 0xFFF9 && c <= 0xFFFB) || c == 0x110BD || c == 0x110CD || (c >= 0x13430 && c <= 0x1343F) ||
         (c >= 0x1BCA0 && c <= 0x1BCA3) || (c >= 0x1D173 && c <= 0x1D17A) || c == 0xE0001 ||
         (c >= 0xE0020 && c <= 0xE007F);
}
// Unicode general category Cc (control): C0, DEL and C1.
bool is_control(uint32_t c) { return c < 0x20 || (c >= 0x7F && c <= 0x9F); }

// Decodes one UTF-8 sequence at s[i]; returns its length (0 = invalid byte) and the code point in cp. Rejects overlong
// forms, surrogates and values above U+10FFFF (strict decoding, CWE-176).
size_t utf8_next(const std::string& s, size_t i, uint32_t& cp) {
  auto b = [&](size_t k) { return static_cast<unsigned char>(s[k]); };
  unsigned char c = b(i);
  size_t n = c < 0x80 ? 1 : (c >> 5) == 0x6 ? 2 : (c >> 4) == 0xE ? 3 : (c >> 3) == 0x1E ? 4 : 0;
  if (n == 0 || i + n > s.size()) return 0;
  cp = n == 1 ? c : n == 2 ? (c & 0x1F) : n == 3 ? (c & 0x0F) : (c & 0x07);
  for (size_t k = 1; k < n; ++k) {
    if ((b(i + k) & 0xC0) != 0x80) return 0;
    cp = (cp << 6) | (b(i + k) & 0x3F);
  }
  static const uint32_t min_cp[5] = {0, 0, 0x80, 0x800, 0x10000};
  if (cp < min_cp[n] || cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF)) return 0;
  return n;
}

std::string sub_str(const json& body, const char* obj, const char* key) {
  if (!body.is_object() || !body.contains(obj) || !body[obj].is_object()) return "";
  return st(body[obj], key);
}

int64_t unix_now() { return static_cast<int64_t>(std::time(nullptr)); }
}  // namespace

std::string activity_text(const std::string& s, size_t n) {
  std::string out;
  size_t kept = 0, i = 0;
  while (i < s.size() && kept < n) {
    uint32_t cp = 0;
    size_t len = utf8_next(s, i, cp);
    if (len == 0) { ++i; continue; }  // SECURITY: an invalid byte is dropped, never copied (CWE-176)
    // SECURITY: no control or format characters reach a viewer or a log (CWE-117).
    if (!is_control(cp) && !is_format(cp)) { out.append(s, i, len); ++kept; }
    i += len;
  }
  return out;
}

std::pair<std::string, std::string> activity_outcome(bool ok, const std::string& code) {
  if (ok) return {"ok", ""};
  std::string c = activity_text(code, 40);
  bool failed = c == "internal" || c == "unavailable" || c == "deadline_exceeded";
  return {failed ? "failed" : "refused", c};
}

int64_t activity_parse_limit(const std::string& query) {
  // Find the first "limit" parameter; percent-escapes and '+' (a space) are decoded as a URL query parser would.
  size_t pos = 0;
  std::string raw;
  bool found = false;
  while (pos <= query.size()) {
    size_t amp = query.find('&', pos);
    std::string kv = query.substr(pos, amp == std::string::npos ? std::string::npos : amp - pos);
    if (kv == "limit" || kv.rfind("limit=", 0) == 0) { raw = kv.size() > 6 ? kv.substr(6) : ""; found = true; break; }
    if (amp == std::string::npos) break;
    pos = amp + 1;
  }
  if (!found) return ACTIVITY_DEFAULT_LIMIT;
  std::string v;
  for (size_t i = 0; i < raw.size(); ++i) {
    if (raw[i] == '+') v += ' ';
    else if (raw[i] == '%' && i + 2 < raw.size() &&
             std::isxdigit(static_cast<unsigned char>(raw[i + 1])) && std::isxdigit(static_cast<unsigned char>(raw[i + 2]))) {
      v += static_cast<char>(std::stoi(raw.substr(i + 1, 2), nullptr, 16));
      i += 2;
    } else v += raw[i];
  }
  // SECURITY: an optional sign and 1 to 18 ASCII digits, base 10, never evaluated (CWE-20); 18 digits fit int64_t.
  size_t start = (!v.empty() && (v[0] == '+' || v[0] == '-')) ? 1 : 0;
  size_t digits = v.size() - start;
  if (digits == 0 || digits > 18) return ACTIVITY_DEFAULT_LIMIT;
  for (size_t i = start; i < v.size(); ++i)
    if (v[i] < '0' || v[i] > '9') return ACTIVITY_DEFAULT_LIMIT;
  return std::stoll(v);
}

void Activity::add_locked(json e) {
  ring_.push_back(std::move(e));
  if (ring_.size() > ACTIVITY_CAP) ring_.pop_front();  // SECURITY: bounded ring (CWE-400)
  ++total_;
}

void Activity::begin(const std::string& cid_in, const std::string& type, const json& body) {
  std::string cid = activity_text(cid_in, 128);  // SECURITY: bounded key (CWE-400)
  if (cid.empty()) return;
  json e = {{"command", activity_text(type, 40)}};
  auto put = [&](const char* k, const std::string& v) { if (!v.empty()) e[k] = v; };
  if (type.rfind("workspace_", 0) == 0 || type.rfind("archive_", 0) == 0) put("workspace", activity_text(st(body, "workspace_id"), 80));
  if (type == "workspace_tool") {
    put("tool", activity_text(st(body, "tool"), 64));
    // SECURITY: only the path argument, never contents or any other argument (CWE-200).
    put("path", activity_text(sub_str(body, "arguments", "path"), PATH_CAP));
  } else if (type == "load_model") {
    put("model", activity_text(sub_str(body, "model", "name"), 120));
  }
  e["time"] = unix_now();
  std::lock_guard<std::mutex> g(mu_);
  if (pending_.size() >= ACTIVITY_WAIT) {
    // The oldest waiting command never got a result here (forwarded or lost): record it as such.
    auto old = pending_.begin();
    for (auto it = pending_.begin(); it != pending_.end(); ++it)
      if (it->second.seq < old->second.seq) old = it;
    json oe = std::move(old->second.e);
    pending_.erase(old);
    oe["outcome"] = "forwarded";
    oe["ms"] = 0;
    add_locked(std::move(oe));
  }
  pending_[cid] = Pending{std::move(e), std::chrono::steady_clock::now(), ++seq_};
}

void Activity::finish(const std::string& cid_in, const std::string* outcome, bool ok, const std::string& code) {
  std::string cid = activity_text(cid_in, 128);
  std::lock_guard<std::mutex> g(mu_);
  auto it = pending_.find(cid);
  if (it == pending_.end()) return;
  json e = std::move(it->second.e);
  e["ms"] = std::chrono::duration_cast<std::chrono::milliseconds>(std::chrono::steady_clock::now() - it->second.start).count();
  pending_.erase(it);
  if (outcome) {
    e["outcome"] = *outcome;
  } else {
    auto oc = activity_outcome(ok, code);
    e["outcome"] = oc.first;
    if (!oc.second.empty()) e["code"] = oc.second;
  }
  add_locked(std::move(e));
}

void Activity::end(const std::string& cid, bool ok, const std::string& code) { finish(cid, nullptr, ok, code); }

void Activity::settle(const std::string& cid) {
  static const std::string fwd = "forwarded";
  finish(cid, &fwd, false, "");
}

void Activity::refused(const std::string& type, const std::string& code) {
  json e = {{"time", unix_now()}, {"command", activity_text(type, 40)}, {"outcome", "refused"}, {"ms", 0}};
  std::string c = activity_text(code, 40);
  if (!c.empty()) e["code"] = c;
  std::lock_guard<std::mutex> g(mu_);
  add_locked(std::move(e));
}

json Activity::list(int64_t limit, uint64_t& total) const {
  if (limit < 1 || limit > static_cast<int64_t>(ACTIVITY_CAP)) limit = ACTIVITY_DEFAULT_LIMIT;
  std::lock_guard<std::mutex> g(mu_);
  json out = json::array();
  for (auto it = ring_.rbegin(); it != ring_.rend() && static_cast<int64_t>(out.size()) < limit; ++it) out.push_back(*it);
  total = total_;
  return out;
}
}  // namespace p2p
