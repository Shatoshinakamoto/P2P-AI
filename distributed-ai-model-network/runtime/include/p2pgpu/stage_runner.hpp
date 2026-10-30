// stage_runner.hpp -- one pipeline stage: frame in -> validate -> backend forward -> frame out.
// Trust boundary: input bytes come from the previous stage's worker (untrusted until validated).
// Security: session id must match, sequence is replay-guarded, payload capped, cancel is honored,
//   and any backend failure moves the session to Failed (ADR-007 abort semantics).
#pragma once
#include <vector>
#include "activation.hpp"
#include "compute_backend.hpp"
#include "execution_plan.hpp"
#include "execution_session.hpp"
#include "framing.hpp"

namespace p2pgpu {

class StageRunner {
 public:
  StageRunner(ComputeBackend& backend, uint64_t session_id, size_t max_payload = kDefaultMaxPayload)
      : backend_(backend), session_id_(session_id), max_payload_(max_payload) {}

  // Call only after authorize_plan() succeeded for this session.
  Status prepare(const StageAssignment& a) {
    if (auto s = session_.transition(SessionState::Authorized); !s.ok()) return s;
    if (auto s = session_.transition(SessionState::Loading); !s.ok()) return s;
    if (auto s = backend_.load_stage(a.layer_begin, a.layer_end); !s.ok()) {
      (void)session_.transition(SessionState::Failed);
      return s;
    }
    return session_.transition(SessionState::Ready);
  }

  // Returns the encoded output frame, or an empty vector for a Cancel frame.
  Result<std::vector<uint8_t>> handle(const std::vector<uint8_t>& frame_bytes) {
    auto f = decode_frame(frame_bytes, max_payload_);
    if (!f.ok()) return f.error();
    const Frame& fr = f.value();
    if (fr.header.session_id != session_id_) return Err(ErrorCode::NotAssigned, "wrong session");
    if (auto s = guard_.accept(session_id_, fr.header.sequence); !s.ok()) return s.error();
    if (fr.header.type == MsgType::Cancel) {
      backend_.release();
      if (auto s = session_.transition(SessionState::Cancelled); !s.ok()) return s.error();
      return std::vector<uint8_t>{};
    }
    if (fr.header.type != MsgType::Activation) return Err(ErrorCode::UnknownMessageType, "unexpected");
    if (session_.state() == SessionState::Ready) (void)session_.transition(SessionState::Running);
    if (session_.state() != SessionState::Running) return Err(ErrorCode::InvalidTransition, "not running");
    auto act = decode_activation(fr.payload);
    if (!act.ok()) return fail(act.error());
    auto out = backend_.forward(act.value());
    if (!out.ok()) return fail(out.error());
    auto enc = encode_activation(out.value());
    if (!enc.ok()) return fail(enc.error());
    return encode_frame(MsgType::Activation, session_id_, out_seq_++, enc.value(), max_payload_);
  }

  SessionState state() const { return session_.state(); }

 private:
  Error fail(Error e) { (void)session_.transition(SessionState::Failed); backend_.release(); return e; }
  ComputeBackend& backend_;
  uint64_t session_id_;
  size_t max_payload_;
  ExecutionSession session_;
  SequenceGuard guard_;
  uint64_t out_seq_ = 0;
};

}  // namespace p2pgpu
