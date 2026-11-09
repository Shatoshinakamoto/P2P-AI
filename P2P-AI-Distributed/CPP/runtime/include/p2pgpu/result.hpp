// result.hpp -- explicit error handling for the runtime (no exceptions on trust boundaries).
// Purpose: every fallible operation returns Result<T>/Status so error states are explicit
//   (AI_INSTRUCTIONS "Make error states explicit").
// Security: fail-closed by construction; callers must inspect ok() (CWE-252, ASVS V7).
// Dependencies: C++20 standard library only.
#pragma once
#include <string>
#include <utility>
#include <variant>

namespace p2pgpu {

// Stable error taxonomy (protocol v0.1 section 8). Values are append-only for compatibility.
enum class ErrorCode {
  BadMagic, UnsupportedVersion, UnknownMessageType, PayloadTooLarge, Truncated,
  ChecksumMismatch, SequenceReplay, SequenceGap, InvalidPlan, PlanExpired,
  PlanTtlTooLong, PlanReplay, UntrustedSigner, BadSignature, ModelNotAllowed,
  NotAssigned, DeviceInvalid, InsufficientCapacity, LatencyTooHigh,
  InvalidTransition, InvalidArgument, Overflow, ResourceExhausted
};

inline const char* to_string(ErrorCode c) {
  switch (c) {
    case ErrorCode::BadMagic: return "BadMagic";
    case ErrorCode::UnsupportedVersion: return "UnsupportedVersion";
    case ErrorCode::UnknownMessageType: return "UnknownMessageType";
    case ErrorCode::PayloadTooLarge: return "PayloadTooLarge";
    case ErrorCode::Truncated: return "Truncated";
    case ErrorCode::ChecksumMismatch: return "ChecksumMismatch";
    case ErrorCode::SequenceReplay: return "SequenceReplay";
    case ErrorCode::SequenceGap: return "SequenceGap";
    case ErrorCode::InvalidPlan: return "InvalidPlan";
    case ErrorCode::PlanExpired: return "PlanExpired";
    case ErrorCode::PlanTtlTooLong: return "PlanTtlTooLong";
    case ErrorCode::PlanReplay: return "PlanReplay";
    case ErrorCode::UntrustedSigner: return "UntrustedSigner";
    case ErrorCode::BadSignature: return "BadSignature";
    case ErrorCode::ModelNotAllowed: return "ModelNotAllowed";
    case ErrorCode::NotAssigned: return "NotAssigned";
    case ErrorCode::DeviceInvalid: return "DeviceInvalid";
    case ErrorCode::InsufficientCapacity: return "InsufficientCapacity";
    case ErrorCode::LatencyTooHigh: return "LatencyTooHigh";
    case ErrorCode::InvalidTransition: return "InvalidTransition";
    case ErrorCode::InvalidArgument: return "InvalidArgument";
    case ErrorCode::Overflow: return "Overflow";
    case ErrorCode::ResourceExhausted: return "ResourceExhausted";
  }
  return "Unknown";
}

struct Error {
  ErrorCode code;
  std::string detail;  // SECURITY: never put secrets/peer keys in detail (CWE-209).
};

struct Unit {};

template <class T>
class Result {
 public:
  Result(T v) : v_(std::move(v)) {}
  Result(Error e) : v_(std::move(e)) {}
  bool ok() const { return std::holds_alternative<T>(v_); }
  const T& value() const { return std::get<T>(v_); }
  T& value() { return std::get<T>(v_); }
  const Error& error() const { return std::get<Error>(v_); }
 private:
  std::variant<T, Error> v_;
};

using Status = Result<Unit>;
inline Status Ok() { return Status{Unit{}}; }
inline Error Err(ErrorCode c, std::string d = {}) { return Error{c, std::move(d)}; }

}  // namespace p2pgpu
