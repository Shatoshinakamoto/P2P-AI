// backend_registry.hpp -- compute-backend availability, preference and fallback selection.
// Purpose: vendor-neutral answer to "which ComputeBackend can this node ACTUALLY run?". Separates three facts
//   that must never be conflated: (1) SDK compiled in, (2) device enumerated, (3) compute implemented.
//   GPU telemetry (nvml/rocm-smi style reports in node-protocol devices[]) is NOT usable compute.
// Inputs: a BackendProbeSource (real system probe, or an injected mock for deterministic tests).
// Trust boundary: preference strings come from operator config/CLI and are parsed against an allow-list.
// Security: fail closed -- an explicitly required GPU backend that is unusable yields an error, never a silent
//   CPU substitution (CWE-755/ASVS V7); error details contain no host paths or secrets (CWE-209).
// Status today: only the CPU reference backend executes operations. CUDA/ROCm/Vulkan are DETECTION ONLY
//   (compute_implemented=false) so they are never selected until a real kernel backend exists.
#pragma once
#include <cstdint>
#include <memory>
#include <string>
#include <vector>
#include "compute_backend.hpp"
#include "result.hpp"

namespace p2pgpu {

// One backend's raw probe result.
struct BackendProbe {
  BackendKind kind = BackendKind::kCpu;
  bool sdk_compiled = false;          // build had the vendor SDK (build-guarded)
  std::vector<std::string> devices;   // device names enumerated through the SDK (may be empty)
  bool compute_implemented = false;   // a ComputeBackend that executes ops exists for this kind
  std::string note;                   // enumeration failure text, if any (no paths/secrets)
};

class BackendProbeSource {
 public:
  virtual ~BackendProbeSource() = default;
  virtual std::vector<BackendProbe> probe() const = 0;
};

// Real probe: CPU always; CUDA/ROCm/Vulkan only when built with P2PGPU_HAVE_CUDA/HIP/VULKAN.
class SystemProbeSource final : public BackendProbeSource {
 public:
  std::vector<BackendProbe> probe() const override;
};

enum class BackendState { kUsable, kSdkNotCompiled, kNoDevice, kComputeNotImplemented };
const char* to_string(BackendState s);

struct BackendCapability {
  BackendKind kind = BackendKind::kCpu;
  BackendState state = BackendState::kSdkNotCompiled;
  uint32_t device_count = 0;
  std::string detail;  // human-readable, actionable reason
  bool usable() const { return state == BackendState::kUsable; }
};

struct SelectionRequest {
  std::vector<BackendKind> preference;  // ordered; empty => CPU
  bool allow_cpu_fallback = true;       // false => error if no listed backend is usable
};

struct BackendSelection {
  BackendKind kind = BackendKind::kCpu;
  bool fell_back = false;                // true if a preferred backend was skipped
  std::vector<std::string> skipped;      // one reason per skipped preference
};

// Parses "vulkan,cuda,cpu" / "auto" (vulkan,cuda,rocm,cpu). Unknown tokens are rejected (allow-list).
Result<std::vector<BackendKind>> parse_backend_preference(const std::string& csv);

class BackendSelector {
 public:
  explicit BackendSelector(const BackendProbeSource& src);
  const std::vector<BackendCapability>& capabilities() const { return caps_; }
  const BackendCapability* find(BackendKind k) const;
  // Picks the first usable preference. Errors (DeviceInvalid) carry every skipped reason.
  Result<BackendSelection> select(const SelectionRequest& req) const;
 private:
  std::vector<BackendCapability> caps_;
};

// Instantiates the executing backend for `k`. Only kCpu is implemented; others return a clear error.
Result<std::unique_ptr<ComputeBackend>> create_backend(BackendKind k);

}  // namespace p2pgpu
