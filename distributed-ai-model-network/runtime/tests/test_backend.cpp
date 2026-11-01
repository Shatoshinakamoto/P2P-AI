// test_backend.cpp -- deterministic tests for backend availability/selection with injected (mock) inventory.
// No GPU/SDK is required or exercised: GPU "devices" here are MOCKS. They prove selection logic only,
// not that CUDA/ROCm/Vulkan compute works on hardware.
#include <cstdio>
#include "p2pgpu/backend_registry.hpp"

using namespace p2pgpu;

static int g_fail = 0, g_pass = 0;
#define CHECK(c) do { if (c) ++g_pass; else { ++g_fail; std::printf("FAIL %s:%d  %s\n", __FILE__, __LINE__, #c); } } while (0)

struct MockProbe final : BackendProbeSource {
  std::vector<BackendProbe> v;
  std::vector<BackendProbe> probe() const override { return v; }
};

static BackendProbe P(BackendKind k, bool sdk, std::vector<std::string> devs, bool impl) {
  BackendProbe p; p.kind = k; p.sdk_compiled = sdk; p.devices = std::move(devs); p.compute_implemented = impl; return p;
}

static MockProbe base() {
  MockProbe m;
  m.v.push_back(P(BackendKind::kCpu, true, {"host-cpu"}, true));
  return m;
}

int main() {
  // Real system probe: CPU usable; GPU compute is never reported usable (detection only).
  {
    SystemProbeSource sys; BackendSelector s(sys);
    const auto* cpu = s.find(BackendKind::kCpu);
    CHECK(cpu && cpu->usable());
    for (auto k : {BackendKind::kCuda, BackendKind::kRocm, BackendKind::kVulkan, BackendKind::kMetal})
      CHECK(!s.find(k) || !s.find(k)->usable());
    auto r = s.select({{BackendKind::kCuda}, true});
    CHECK(r.ok() && r.value().kind == BackendKind::kCpu && r.value().fell_back);
    auto strict = s.select({{BackendKind::kCuda}, false});
    CHECK(!strict.ok() && strict.error().code == ErrorCode::DeviceInvalid);
  }
  // Empty preference => CPU, no fallback flag.
  {
    auto m = base(); BackendSelector s(m);
    auto r = s.select({});
    CHECK(r.ok() && r.value().kind == BackendKind::kCpu && !r.value().fell_back);
  }
  // Missing SDK.
  {
    auto m = base(); m.v.push_back(P(BackendKind::kCuda, false, {}, false));
    BackendSelector s(m);
    CHECK(s.find(BackendKind::kCuda)->state == BackendState::kSdkNotCompiled);
    auto r = s.select({{BackendKind::kCuda}, false});
    CHECK(!r.ok() && r.error().detail.find("SDK not compiled") != std::string::npos);
  }
  // SDK present but unavailable device.
  {
    auto m = base(); m.v.push_back(P(BackendKind::kRocm, true, {}, true));
    BackendSelector s(m);
    CHECK(s.find(BackendKind::kRocm)->state == BackendState::kNoDevice);
    auto r = s.select({{BackendKind::kRocm}, false});
    CHECK(!r.ok() && r.error().detail.find("no device") != std::string::npos);
  }
  // Telemetry-style detection without compute is not usable.
  {
    auto m = base(); m.v.push_back(P(BackendKind::kVulkan, true, {"Mock GPU"}, false));
    BackendSelector s(m);
    CHECK(s.find(BackendKind::kVulkan)->state == BackendState::kComputeNotImplemented);
    CHECK(!s.select({{BackendKind::kVulkan}, false}).ok());
  }
  // Preference order and fallback among mock usable GPUs.
  {
    auto m = base();
    m.v.push_back(P(BackendKind::kVulkan, true, {"Mock AMD"}, true));
    m.v.push_back(P(BackendKind::kCuda, true, {"Mock NVIDIA"}, true));
    BackendSelector s(m);
    auto a = s.select({{BackendKind::kCuda, BackendKind::kVulkan}, false});
    CHECK(a.ok() && a.value().kind == BackendKind::kCuda && !a.value().fell_back);
    auto b = s.select({{BackendKind::kRocm, BackendKind::kVulkan}, false});  // rocm unknown -> vulkan
    CHECK(b.ok() && b.value().kind == BackendKind::kVulkan && b.value().fell_back && b.value().skipped.size() == 1);
    auto c = s.select({{BackendKind::kRocm}, true});
    CHECK(c.ok() && c.value().kind == BackendKind::kCpu && c.value().fell_back);
    auto d = s.select({{BackendKind::kRocm}, false});
    CHECK(!d.ok() && d.error().detail.find("not known") != std::string::npos);
  }
  // Preference parsing (allow-list).
  {
    auto a = parse_backend_preference("vulkan, cuda,cpu");
    CHECK(a.ok() && a.value().size() == 3 && a.value()[0] == BackendKind::kVulkan);
    auto h = parse_backend_preference("hip");
    CHECK(h.ok() && h.value()[0] == BackendKind::kRocm);
    auto au = parse_backend_preference("auto");
    CHECK(au.ok() && au.value().back() == BackendKind::kCpu);
    CHECK(!parse_backend_preference("cuda;rm").ok());
    CHECK(!parse_backend_preference("opencl").ok());
    CHECK(!parse_backend_preference("directml").ok());  // not aliased to vulkan
    CHECK(!parse_backend_preference(std::string(300, 'a')).ok());
  }
  // create_backend: CPU works and executes; GPU kinds give clear errors.
  {
    auto cpu = create_backend(BackendKind::kCpu);
    CHECK(cpu.ok() && cpu.value()->load_stage(0, 2).ok());
    for (auto k : {BackendKind::kCuda, BackendKind::kRocm, BackendKind::kVulkan, BackendKind::kMetal}) {
      auto r = create_backend(k);
      CHECK(!r.ok() && r.error().code == ErrorCode::DeviceInvalid);
    }
  }
  std::printf("backend tests: %d passed, %d failed\n", g_pass, g_fail);
  return g_fail == 0 ? 0 : 1;
}
