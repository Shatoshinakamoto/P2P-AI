// Discovery suggest mode (src/discovery.cpp): shared protocol vector, strict parsing, filters, ranking, hysteresis.
#include <chrono>
#include <fstream>
#include <sstream>
#include <thread>
#include "../src/p2p.hpp"
#include "test.hpp"

using namespace p2p;

static json proto_vectors() {
  std::ifstream f(PROTOCOL_VECTORS_PATH, std::ios::binary);
  CHECK(f.good());
  std::stringstream ss;
  ss << f.rdbuf();
  return json::parse(ss.str());
}

TEST(discovery_shared_vector) {
  json v = proto_vectors();
  std::string text = v["advert"];
  int64_t now = v["now"];
  Advert a;
  CHECK_EQ(verify_advert(text, now, false, a), std::string());
  CHECK_EQ(a.gateway_id, v["probe"]["gateway_id"].get<std::string>());
  CHECK_EQ(canon_json(parse_strict(text)), text);
  json p = v["probe"];
  CHECK(verify_probe_reply(p.dump(), p["nonce"], a, p["ts"]));
  p["nonce"] = std::string(32, 'f');
  CHECK(!verify_probe_reply(p.dump(), std::string(32, 'f'), a, v["probe"]["ts"]));
}

// ADR-026 (2026-11-16): the relayed advert verifies; every refusal case fails with the reference error code.
TEST(discovery_reach_vectors) {
  json v = proto_vectors();
  int64_t now = v["now"];
  Advert a;
  CHECK_EQ(verify_advert(v["advert_reach"].get<std::string>(), now, false, a), std::string());
  CHECK_EQ(a.relays.size(), (size_t)1);
  CHECK_EQ(a.relays[0], std::string("https://relay.example.org/"));
  CHECK_EQ(a.rendezvous.size(), (size_t)1);
  CHECK_EQ(v["advert_reach_refused"].size(), (size_t)11);
  for (auto& c : v["advert_reach_refused"]) {
    Advert b;
    std::string got = verify_advert(c["text"].get<std::string>(), now, false, b);
    if (got != c["error"].get<std::string>()) std::fprintf(stderr, "case %s: %s\n", c["name"].get<std::string>().c_str(), got.c_str());
    CHECK_EQ(got, c["error"].get<std::string>());
  }
}

// ADR-028 client side (2026-11-17): the listed-for-users advert verifies; every refused client_access case fails with
// the reference error code; a plain advert is not listed for users.
TEST(discovery_client_access_vectors) {
  json v = proto_vectors();
  int64_t now = v["now"];
  Advert a;
  CHECK_EQ(verify_advert(v["advert_client"].get<std::string>(), now, false, a), std::string());
  CHECK(a.client_access);
  CHECK_EQ(v["advert_client_refused"].size(), (size_t)14);
  for (auto& c : v["advert_client_refused"]) {
    Advert b;
    std::string got = verify_advert(c["text"].get<std::string>(), now, false, b);
    if (got != c["error"].get<std::string>()) std::fprintf(stderr, "case %s: %s\n", c["name"].get<std::string>().c_str(), got.c_str());
    CHECK_EQ(got, c["error"].get<std::string>());
  }
  Advert plain;
  CHECK_EQ(verify_advert(v["advert"].get<std::string>(), now, false, plain), std::string());
  CHECK(!plain.client_access);
}

// ADR-037 P3c (2026-12-01): the own-sandbox vector verifies with offers_sandbox; each refused offers case fails like
// the reference.
TEST(discovery_offers_vectors) {
  json v = proto_vectors();
  int64_t now = v["now"];
  Advert a;
  CHECK_EQ(verify_advert(v["advert_offers"].get<std::string>(), now, false, a), std::string());
  CHECK(a.offers_sandbox);
  CHECK_EQ(v["advert_offers_refused"].size(), (size_t)5);
  for (auto& c : v["advert_offers_refused"]) {
    Advert b;
    CHECK_EQ(verify_advert(c["text"].get<std::string>(), now, false, b), c["error"].get<std::string>());
  }
  Advert plain;
  CHECK_EQ(verify_advert(v["advert"].get<std::string>(), now, false, plain), std::string());
  CHECK(!plain.offers_sandbox);
}

TEST(discovery_refusals) {
  json v = proto_vectors();
  std::string text = v["advert"];
  int64_t now = v["now"];
  auto code = [&](const std::function<void(json&)>& f) {
    json m = json::parse(text);
    f(m);
    Advert a;
    return verify_advert(m.dump(), now, false, a);
  };
  CHECK_EQ(code([](json& m) { m["offers_public"] = true; }), std::string("bad_signature"));
  CHECK_EQ(code([](json& m) { m["gateway_id"] = std::string(40, '0'); }), std::string("bad_id"));
  CHECK_EQ(code([](json& m) { m["extra"] = 1; }), std::string("bad_shape"));
  CHECK_EQ(code([](json& m) { m["node_public_key"] = "zz"; }), std::string("bad_shape"));
  CHECK_EQ(code([](json& m) { m["enrollment"] = "anyone"; }), std::string("bad_enrollment"));
  CHECK_EQ(code([](json& m) { m["endpoints"]["api"] = "http://gw.example.org/"; }), std::string("bad_endpoint"));
  CHECK_EQ(code([](json& m) { m["endpoints"]["probe"] = "https://127.0.0.1/"; }), std::string("bad_endpoint"));
  CHECK_EQ(code([](json& m) { m["hub_url"] = "https://gw.example.org:8443/"; }), std::string("bad_shape"));
  CHECK_EQ(code([](json& m) { m["hub_public_key"] = std::string(64, '2'); }), std::string("bad_shape"));
  CHECK_EQ(code([](json& m) { m.erase("sig"); }), std::string("bad_signature"));
  Advert a;
  CHECK_EQ(verify_advert("{\"v\":1,\"v\":1}", now, false, a), std::string("bad_json"));
  CHECK_EQ(verify_advert("{\"seq\":1.5}", now, false, a), std::string("bad_json"));
  CHECK_EQ(verify_advert("not json", now, false, a), std::string("bad_json"));
  CHECK_EQ(verify_advert(text, 1800003600, false, a), std::string("expired"));
  CHECK_EQ(verify_advert(text, 1800000000 - 500, false, a), std::string("bad_time"));
}

TEST(discovery_url_rules) {
  CHECK(valid_ad_url("https://gw.example.org", false));
  CHECK(valid_ad_url("https://8.8.8.8", false));
  for (const char* u : {"http://gw.example.org", "https://localhost", "https://127.0.0.1", "https://10.0.0.5", "https://169.254.169.254",
                        "https://[2001:db8::1]", "https://2130706433", "https://u:p@gw.example.org", "https://gw.example.org#x", "https://x.internal"})
    CHECK(!valid_ad_url(u, false));
}

TEST(discovery_config_rules) {
  Config c;
  c.discovery = "suggest";
  c.discovery_directories = {"https://dir.example.org"};
  validate_discovery(c);
  auto bad = [&](const std::function<void(Config&)>& f) {
    Config x = c;
    f(x);
    bool threw = false;
    try { validate_discovery(x); } catch (const std::runtime_error&) { threw = true; }
    return threw;
  };
  CHECK(bad([](Config& x) { x.discovery = "bogus"; }));
  CHECK(bad([](Config& x) { x.discovery_directories.clear(); }));
  CHECK(bad([](Config& x) { x.discovery_directories = {"http://x.org"}; }));
  CHECK(bad([](Config& x) { x.discovery_probes = 0; }));
  CHECK(bad([](Config& x) { x.discovery_denylist = {""}; }));
  Config off;
  off.discovery_directories = {"junk"};
  validate_discovery(off);
  bool threw = false;
  try { parse_config("{\"gateway_url\":\"https://g.example.org\",\"gateway_id\":\"g\",\"gateway_public_key_hex\":\"" + std::string(64, '0') + "\",\"discovery\":\"auto\"}"); }
  catch (const std::runtime_error&) { threw = true; }
  CHECK(threw);
}

TEST(discovery_hysteresis) {
  json r = json::array({{{"gateway_id", "a"}, {"median_ms", 30.0}}, {{"gateway_id", "b"}, {"median_ms", 100.0}}, {{"gateway_id", "c"}, {"median_ms", 45.0}}});
  CHECK_EQ(select_gateway("", r), std::string("a"));
  CHECK_EQ(select_gateway("b", r), std::string("a"));
  CHECK_EQ(select_gateway("c", r), std::string("c"));
  CHECK_EQ(select_gateway("gone", r), std::string("a"));
  CHECK_EQ(select_gateway("a", json::array()), std::string());
  // reputation: a gateway that failed a probe in the last 4 rounds is not switched to
  auto ent = [](const std::string& id, double ms) { return json{{"gateway_id", id}, {"median_ms", ms}}; };
  json up = json::array({ent("flaky", 5), ent("steady", 100)}), only = json::array({ent("steady", 100)});
  json none = json::object(), fail = json{{"flaky", "probe failed"}, {"x", "denylisted"}};
  GatewayHistory h;
  for (auto* round : {&up, &only, &up, &up, &up}) {
    h.record(*round, round == &only ? fail : none);
    CHECK_EQ(select_gateway("steady", switch_candidates("steady", *round, h)), std::string("steady"));
  }
  CHECK_EQ(h.get("flaky"), std::string("0111"));
  CHECK_EQ(h.get("x"), std::string());
  h.record(up, none);
  CHECK_EQ(select_gateway("steady", switch_candidates("steady", up, h)), std::string("flaky"));
  GatewayHistory h2;
  json with_new = json::array({ent("new", 5), ent("steady", 100)});
  h2.record(only, none);
  h2.record(with_new, none);
  CHECK_EQ(select_gateway("gone", switch_candidates("gone", with_new, h2)), std::string("steady"));
  CHECK_EQ(select_gateway("", switch_candidates("", with_new, GatewayHistory())), std::string("new"));
  GatewayHistory h3;
  for (size_t i = 0; i < GatewayHistory::kMaxGateways + 10; i++) h3.record(json::array({ent("g" + std::to_string(i), 1)}), none);
  CHECK_EQ(h3.size(), GatewayHistory::kMaxGateways);
  CHECK_EQ(h3.get("g0"), std::string());
}

namespace {
struct Gw {
  Identity id;
  std::string gid;
  explicit Gw(uint8_t n) : id(std::vector<uint8_t>(32, n)), gid(id.peer_id) {}
  std::string host() const { return gid.substr(0, 6); }
  std::string advert(int64_t seq, const std::string& enrollment, int64_t now) const {
    json m = {{"v", 1}, {"gateway_id", gid}, {"public_key", base64_encode(id.pub)},
              {"endpoints", {{"api", "https://" + host() + ".example.org/"}, {"attach", "https://" + host() + ".example.org:8090/"}, {"probe", "https://" + host() + ".example.org/v1/probe"}}},
              {"seq", seq}, {"issued_at", now - 100}, {"expires_at", now + 3000}, {"node_gateway_id", "gw-1"}, {"node_public_key", std::string(64, '1')},
              {"enrollment", enrollment}, {"offers_public", false}, {"hub_url", ""}, {"hub_public_key", ""},
              {"summary", {{"models", json::array({"m"})}, {"nodes", {{"private", 0}, {"trusted", 1}, {"public", 0}}}, {"region", "eu"}}}, {"terms_url", ""}, {"contact", ""}};
    std::string body = "P2PAD-V1\n" + canon_json(m);
    m["sig"] = base64_encode(id.sign(std::vector<uint8_t>(body.begin(), body.end())));
    return canon_json(m);
  }
};
}  // namespace

TEST(discovery_ranks_filters_and_probes) {
  const int64_t NOW = 1800000000;
  Gw fast(1), slow(2), closed(3);
  json adverts = json::array({fast.advert(5, "open", NOW), fast.advert(4, "open", NOW), slow.advert(5, "open", NOW), closed.advert(5, "closed", NOW), "garbage"});
  Fetch fetch = [&](const std::string& url, size_t, std::string& body) {
    if (url.size() > 11 && url.compare(url.size() - 11, 11, "/v1/adverts") == 0) { body = json{{"adverts", adverts}}.dump(); return true; }
    for (const Gw* g : {&fast, &slow}) {
      if (url.rfind("https://" + g->host() + ".example.org", 0) != 0) continue;
      std::string nonce = url.substr(url.find("nonce=") + 6);
      if (g == &slow) std::this_thread::sleep_for(std::chrono::milliseconds(40));
      std::string msg = "P2PPROBE-V1\n" + nonce + "\n" + std::to_string(NOW) + "\n" + g->gid;
      body = json{{"gateway_id", g->gid}, {"nonce", nonce}, {"ts", NOW}, {"sig", base64_encode(g->id.sign(std::vector<uint8_t>(msg.begin(), msg.end())))}}.dump();
      return true;
    }
    return false;
  };
  Config cfg;
  cfg.discovery = "suggest";
  cfg.discovery_directories = {"https://dir.example.org"};
  cfg.discovery_probes = 3;
  json r = discover(cfg, NOW, fetch);
  CHECK_EQ(r["gateways"].size(), (size_t)2);
  CHECK_EQ(r["gateways"][0]["gateway_id"].get<std::string>(), fast.gid);
  CHECK_EQ(r["gateways"][1]["gateway_id"].get<std::string>(), slow.gid);
  CHECK_EQ(r["rejected"][closed.gid].get<std::string>(), std::string("enrollment closed (no token)"));
  CHECK(r["rejected"].dump().find("garbage") == std::string::npos);
  Config c2 = cfg;
  c2.discovery_denylist = {fast.gid};
  r = discover(c2, NOW, fetch);
  CHECK_EQ(r["gateways"].size(), (size_t)1);
  CHECK_EQ(r["rejected"][fast.gid].get<std::string>(), std::string("denylisted"));
  c2 = cfg;
  c2.discovery_allow_regions = {"us"};
  CHECK_EQ(discover(c2, NOW, fetch)["gateways"].size(), (size_t)0);
  c2 = cfg;
  c2.discovery = "off";
  CHECK_EQ(discover(c2, NOW, fetch)["rejected"]["discovery"].get<std::string>(), std::string("off"));
}

TEST(discovery_auto_picks_fastest_open) {
  const int64_t NOW = 1800000000;
  Gw fast(1), slow(2), appr(3);
  json adverts = json::array({fast.advert(5, "open", NOW), slow.advert(5, "open", NOW), appr.advert(5, "approval", NOW)});
  Fetch fetch = [&](const std::string& url, size_t, std::string& body) {
    if (url.size() > 11 && url.compare(url.size() - 11, 11, "/v1/adverts") == 0) { body = json{{"adverts", adverts}}.dump(); return true; }
    for (const Gw* g : {&fast, &slow, &appr}) {
      if (url.rfind("https://" + g->host() + ".example.org", 0) != 0) continue;
      std::string nonce = url.substr(url.find("nonce=") + 6);
      if (g == &slow) std::this_thread::sleep_for(std::chrono::milliseconds(40));
      std::string msg = "P2PPROBE-V1\n" + nonce + "\n" + std::to_string(NOW) + "\n" + g->gid;
      body = json{{"gateway_id", g->gid}, {"nonce", nonce}, {"ts", NOW}, {"sig", base64_encode(g->id.sign(std::vector<uint8_t>(msg.begin(), msg.end())))}}.dump();
      return true;
    }
    return false;
  };
  Config cfg;
  cfg.discovery = "auto";
  cfg.discovery_directories = {"https://dir.example.org"};
  cfg.discovery_probes = 3;
  Config out;
  std::string id;
  double ms = 0;
  CHECK_EQ(resolve_auto(cfg, NOW, fetch, out, id, ms), std::string());
  CHECK_EQ(id, fast.gid);
  CHECK_EQ(out.gateway_url, std::string("https://" + fast.host() + ".example.org:8090"));
  CHECK_EQ(out.gateway_id, std::string("gw-1"));
  CHECK_EQ(out.gateway_public_key_hex, std::string(64, '1'));
  // Re-selection: staying on a gateway that is still verified and not clearly slower reports no change; a gone one changes.
  bool changed = true;
  GatewayHistory hist;
  CHECK_EQ(resolve_auto(cfg, NOW, fetch, out, id, ms, "", nullptr, &hist), std::string());
  CHECK_EQ(resolve_auto(cfg, NOW, fetch, out, id, ms, fast.gid, &changed, &hist), std::string());
  CHECK(!changed);
  CHECK_EQ(resolve_auto(cfg, NOW, fetch, out, id, ms, "gone", &changed, &hist), std::string());
  CHECK(changed);
  CHECK_EQ(id, fast.gid);
  adverts = json::array({appr.advert(5, "approval", NOW)});
  CHECK(!resolve_auto(cfg, NOW, fetch, out, id, ms).empty());
  CHECK(!resolve_auto(cfg, NOW, fetch, out, id, ms, fast.gid, &changed).empty());
  cfg.discovery = "suggest";
  CHECK(!resolve_auto(cfg, NOW, fetch, out, id, ms).empty());
}
