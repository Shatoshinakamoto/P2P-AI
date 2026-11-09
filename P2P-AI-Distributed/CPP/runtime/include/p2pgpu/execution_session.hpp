// execution_session.hpp -- ExecutionSession state machine (protocol v0.1 section 6).
// States: Created -> Authorized -> Loading -> Ready -> Running -> Completed;
//   Cancelled/Failed reachable from any non-terminal state. Terminal states accept nothing.
// Security: illegal transitions are rejected (CWE-841 improper enforcement of behavioral workflow).
#pragma once
#include "result.hpp"

namespace p2pgpu {

enum class SessionState { Created, Authorized, Loading, Ready, Running, Completed, Cancelled, Failed };

inline bool is_terminal(SessionState s) {
  return s == SessionState::Completed || s == SessionState::Cancelled || s == SessionState::Failed;
}

class ExecutionSession {
 public:
  SessionState state() const { return state_; }
  Status transition(SessionState to) {
    if (is_terminal(state_)) return Err(ErrorCode::InvalidTransition, "terminal");
    const bool abort_ok = (to == SessionState::Cancelled || to == SessionState::Failed);
    bool legal = abort_ok;
    switch (state_) {
      case SessionState::Created: legal = legal || to == SessionState::Authorized; break;
      case SessionState::Authorized: legal = legal || to == SessionState::Loading; break;
      case SessionState::Loading: legal = legal || to == SessionState::Ready; break;
      case SessionState::Ready: legal = legal || to == SessionState::Running; break;
      case SessionState::Running: legal = legal || to == SessionState::Completed; break;
      default: break;
    }
    if (!legal) return Err(ErrorCode::InvalidTransition);
    state_ = to;
    return Ok();
  }
 private:
  SessionState state_ = SessionState::Created;
};

}  // namespace p2pgpu
