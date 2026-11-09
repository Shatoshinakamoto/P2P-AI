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
#include "control_plane.hpp"
#include "framing.hpp"
#include "metrics.hpp"

namespace p2pgpu {

class StageRunner {
 public:
  StageRunner(ComputeBackend& backend, uint64_t session_id, size_t max_payload = kDefaultMaxPayload)
      : backend_(backend), session_id_(session_id), max_payload_(max_payload) {}

  void set_metrics(Metrics* m) { metrics_ = m; }

  // Snapshot sufficient to resume this stage on a fresh runner after failure.
  Checkpoint checkpoint() const {
    Checkpoint c; c.session_id = session_id_; c.layer_begin = begin_; c.layer_end = end_;
    c.next_in_seq = in_seq_; c.next_out_seq = out_seq_; c.completed_frames = completed_;
    return c;
  }

  // Recovery: re-prepare the stage and reinstate sequence counters so the
  // upstream peer can resend from next_in_seq without replay rejection.
  // SECURITY: checkpoint must match this session/assignment (CWE-345).
  Status resume(const StageAssignment& a, const Checkpoint& c) {
    if (c.session_id != session_id_ || c.layer_begin != a.layer_begin || c.layer_end != a.layer_end)
      return Err(ErrorCode::NotAssigned, "checkpoint does not match assignment");
    if (auto s = prepare(a); !s.ok()) return s;
    if (auto s = guard_.restore(session_id_, c.next_in_seq); !s.ok()) return s;
    in_seq_ = c.next_in_seq; out_seq_ = c.next_out_seq; completed_ = c.completed_frames;
    if (metrics_) metrics_->inc("session_recovered");
    return Ok();
  }

  // Mark a running session complete (all frames processed).
  Status finish() { return session_.transition(SessionState::Completed); }

  // Call only after authorize_plan() succeeded for this session.
  Status prepare(const StageAssignment& a) {
    begin_ = a.layer_begin; end_ = a.layer_end;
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
    if (auto s = guard_.accept(session_id_, fr.header.sequence); !s.ok()) {
      if (metrics_) metrics_->inc("frames_rejected");
      return s.error();
    }
    ++in_seq_;
    if (metrics_) { metrics_->inc("frames_in"); metrics_->inc("bytes_in", fr.payload.size()); }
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
    ScopedTimer timer(metrics_, "forward");
    auto out = backend_.forward(act.value());
    if (!out.ok()) return fail(out.error());
    auto enc = encode_activation(out.value());
    if (!enc.ok()) return fail(enc.error());
    ++completed_;
    if (metrics_) { metrics_->inc("frames_out"); metrics_->inc("bytes_out", enc.value().size()); }
    return encode_frame(MsgType::Activation, session_id_, out_seq_++, enc.value(), max_payload_);
  }

  SessionState state() const { return session_.state(); }

 private:
  Error fail(Error e) {
    if (metrics_) metrics_->inc("session_failed");
    (void)session_.transition(SessionState::Failed); backend_.release(); return e; }
  ComputeBackend& backend_;
  uint64_t session_id_;
  size_t max_payload_;
  ExecutionSession session_;
  SequenceGuard guard_;
  uint64_t out_seq_ = 0, in_seq_ = 0, completed_ = 0;
  uint32_t begin_ = 0, end_ = 0;
  Metrics* metrics_ = nullptr;
};

}  // namespace p2pgpu
