// backend_registry.cpp -- see backend_registry.hpp. Vendor SDK use is confined to this file and build-guarded
// (P2PGPU_HAVE_CUDA / P2PGPU_HAVE_HIP / P2PGPU_HAVE_VULKAN) so machines without SDKs build unchanged.
// SECURITY: device names from drivers are untrusted strings; they are length-capped and stripped of control
//   characters before use (CWE-117 log injection). SDK failures degrade to "no device", never crash (fail closed).
// NOTE: the SDK-guarded code paths are compile-guarded only; they have NOT been built or run on this project's
//   CI (no SDK/hardware). They only ENUMERATE devices; no kernels are executed.
#include "p2pgpu/backend_registry.hpp"

#include <algorithm>
#include <cstddef>

#if defined(P2PGPU_HAVE_CUDA)
#include <cuda_runtime_api.h>
#endif
#if defined(P2PGPU_HAVE_HIP)
#include <hip/hip_runtime_api.h>
#endif
#if defined(P2PGPU_HAVE_VULKAN)
#include <vulkan/vulkan.h>
#endif

namespace p2pgpu {

namespace {

[[maybe_unused]] std::string sanitize_name(const char* raw) {
  std::string s;
  for (size_t i = 0; raw && raw[i] != '\0' && i < 128; ++i) {
    unsigned char c = static_cast<unsigned char>(raw[i]);
    s.push_back(c >= 0x20 && c != 0x7f ? static_cast<char>(c) : '?');
  }
  return s;
}

BackendProbe make_probe(BackendKind k, bool sdk) {
  BackendProbe p;
  p.kind = k;
  p.sdk_compiled = sdk;
  return p;
}

#if defined(P2PGPU_HAVE_CUDA)
BackendProbe probe_cuda() {
  BackendProbe p = make_probe(BackendKind::kCuda, true);
  int n = 0;
  if (cudaGetDeviceCount(&n) != cudaSuccess) { p.note = "cudaGetDeviceCount failed (driver missing?)"; return p; }
  for (int i = 0; i < n; ++i) {
    cudaDeviceProp prop;
    if (cudaGetDeviceProperties(&prop, i) == cudaSuccess) p.devices.push_back(sanitize_name(prop.name));
  }
  return p;
}
#else
BackendProbe probe_cuda() { return make_probe(BackendKind::kCuda, false); }
#endif

#if defined(P2PGPU_HAVE_HIP)
BackendProbe probe_hip() {
  BackendProbe p = make_probe(BackendKind::kRocm, true);
  int n = 0;
  if (hipGetDeviceCount(&n) != hipSuccess) { p.note = "hipGetDeviceCount failed (driver missing?)"; return p; }
  for (int i = 0; i < n; ++i) {
    hipDeviceProp_t prop;
    if (hipGetDeviceProperties(&prop, i) == hipSuccess) p.devices.push_back(sanitize_name(prop.name));
  }
  return p;
}
#else
BackendProbe probe_hip() { return make_probe(BackendKind::kRocm, false); }
#endif

#if defined(P2PGPU_HAVE_VULKAN)
BackendProbe probe_vulkan() {
  BackendProbe p = make_probe(BackendKind::kVulkan, true);
  VkApplicationInfo app{};
  app.sType = VK_STRUCTURE_TYPE_APPLICATION_INFO;
  app.pApplicationName = "p2pgpu";
  app.apiVersion = VK_API_VERSION_1_1;
  VkInstanceCreateInfo ci{};
  ci.sType = VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO;
  ci.pApplicationInfo = &app;
  VkInstance inst = VK_NULL_HANDLE;
  if (vkCreateInstance(&ci, nullptr, &inst) != VK_SUCCESS) { p.note = "vkCreateInstance failed (no Vulkan loader/ICD?)"; return p; }
  uint32_t n = 0;
  if (vkEnumeratePhysicalDevices(inst, &n, nullptr) == VK_SUCCESS && n > 0) {
    n = std::min<uint32_t>(n, 16);  // SECURITY: bound driver-controlled count
    std::vector<VkPhysicalDevice> devs(n);
    if (vkEnumeratePhysicalDevices(inst, &n, devs.data()) == VK_SUCCESS || n > 0) {
      for (uint32_t i = 0; i < n; ++i) {
        VkPhysicalDeviceProperties props;
        vkGetPhysicalDeviceProperties(devs[i], &props);
        p.devices.push_back(sanitize_name(props.deviceName));
      }
    }
  }
  vkDestroyInstance(inst, nullptr);
  return p;
}
#else
BackendProbe probe_vulkan() { return make_probe(BackendKind::kVulkan, false); }
#endif

}  // namespace

std::vector<BackendProbe> SystemProbeSource::probe() const {
  std::vector<BackendProbe> v;
  BackendProbe cpu = make_probe(BackendKind::kCpu, true);
  cpu.devices.push_back("host-cpu");
  cpu.compute_implemented = true;  // CpuBackend / GgufCpuBackend execute real (reference) operations
  v.push_back(std::move(cpu));
  // GPU backends: detection only; compute_implemented stays false until a real kernel backend lands.
  v.push_back(probe_vulkan());
  v.push_back(probe_cuda());
  v.push_back(probe_hip());
  v.push_back(make_probe(BackendKind::kMetal, false));
  return v;
}

const char* to_string(BackendState s) {
  switch (s) {
    case BackendState::kUsable: return "usable";
    case BackendState::kSdkNotCompiled: return "sdk-not-compiled";
    case BackendState::kNoDevice: return "no-device";
    case BackendState::kComputeNotImplemented: return "compute-not-implemented";
  }
  return "unknown";
}

Result<std::vector<BackendKind>> parse_backend_preference(const std::string& csv) {
  std::vector<BackendKind> out;
  if (csv.size() > 256) return Err(ErrorCode::InvalidArgument, "backend preference too long");
  std::string tok;
  auto flush = [&]() -> bool {
    if (tok.empty()) return true;
    if (tok == "auto") {
      for (auto k : {BackendKind::kVulkan, BackendKind::kCuda, BackendKind::kRocm, BackendKind::kCpu}) out.push_back(k);
    } else if (tok == "cpu") out.push_back(BackendKind::kCpu);
    else if (tok == "cuda") out.push_back(BackendKind::kCuda);
    else if (tok == "rocm" || tok == "hip") out.push_back(BackendKind::kRocm);
    else if (tok == "vulkan") out.push_back(BackendKind::kVulkan);
    else if (tok == "metal") out.push_back(BackendKind::kMetal);
    else return false;
    tok.clear();
    return true;
  };
  for (char c : csv) {
    if (c == ',') { if (!flush()) return Err(ErrorCode::InvalidArgument, "unknown backend in preference list"); }
    else if (c != ' ') tok.push_back(c);
  }
  if (!flush()) return Err(ErrorCode::InvalidArgument, "unknown backend in preference list");
  return out;
}

BackendSelector::BackendSelector(const BackendProbeSource& src) {
  for (const auto& p : src.probe()) {
    BackendCapability c;
    c.kind = p.kind;
    c.device_count = static_cast<uint32_t>(p.devices.size());
    const std::string nm = backend_kind_name(p.kind);
    if (!p.sdk_compiled) {
      c.state = BackendState::kSdkNotCompiled;
      c.detail = nm + ": SDK not compiled into this build (rebuild with the " + nm + " SDK installed)";
    } else if (p.devices.empty()) {
      c.state = BackendState::kNoDevice;
      c.detail = nm + ": no device available" + (p.note.empty() ? "" : " (" + p.note + ")");
    } else if (!p.compute_implemented) {
      c.state = BackendState::kComputeNotImplemented;
      c.detail = nm + ": device detected but no compute backend is implemented (detection only)";
    } else {
      c.state = BackendState::kUsable;
      c.detail = nm + ": usable";
    }
    caps_.push_back(std::move(c));
  }
}

const BackendCapability* BackendSelector::find(BackendKind k) const {
  for (const auto& c : caps_) if (c.kind == k) return &c;
  return nullptr;
}

Result<BackendSelection> BackendSelector::select(const SelectionRequest& req) const {
  BackendSelection sel;
  std::vector<BackendKind> prefs = req.preference;
  if (prefs.empty()) prefs.push_back(BackendKind::kCpu);
  std::string all;
  for (BackendKind k : prefs) {
    const BackendCapability* c = find(k);
    if (c && c->usable()) {
      sel.kind = k;
      sel.fell_back = !sel.skipped.empty();
      return sel;
    }
    std::string why = c ? c->detail : std::string(backend_kind_name(k)) + ": not known to this build";
    sel.skipped.push_back(why);
    all += (all.empty() ? "" : "; ") + why;
  }
  const BackendCapability* cpu = find(BackendKind::kCpu);
  if (req.allow_cpu_fallback && cpu && cpu->usable()) {
    sel.kind = BackendKind::kCpu;
    sel.fell_back = true;
    return sel;
  }
  return Err(ErrorCode::DeviceInvalid, "no usable compute backend: " + all);
}

Result<std::unique_ptr<ComputeBackend>> create_backend(BackendKind k) {
  if (k == BackendKind::kCpu) return std::unique_ptr<ComputeBackend>(std::make_unique<CpuBackend>());
  return Err(ErrorCode::DeviceInvalid,
             std::string(backend_kind_name(k)) + " compute backend is not implemented; use cpu");
}

}  // namespace p2pgpu
