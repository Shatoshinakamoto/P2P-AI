// Package policy is the worker-side authorization gate for gateway commands.
//
// Purpose: ADR-004/006 -- the worker accepts ONLY a closed set of typed operations and enforces
// its own local policy regardless of what the gateway (or a stolen gateway key) asks for.
//
// Trust boundary: every Request is untrusted until Authorize returns nil. Signature/mTLS/replay
// verification happens BEFORE this package (TODO(security): implement in worker/internal/auth).
//
// Security: CWE-78/CWE-77 (no command execution surface: unknown ops are denied), CWE-770
// (model cap, context cap, thermal/utilization limits), ASVS V4 deny-by-default, NIST AC-3/AC-6.
//
// STATUS: written without a Go toolchain in the authoring sandbox; run `go vet ./... && go test ./...`.
package policy

import (
	"errors"
	"fmt"
)

// Operation is the closed set of commands a worker will ever perform.
type Operation string

const (
	OpLoadModel    Operation = "LOAD_MODEL"
	OpRunInference Operation = "RUN_INFERENCE"
	OpUnloadModel  Operation = "UNLOAD_MODEL"
	OpHealthCheck  Operation = "HEALTH_CHECK"
	OpCancelJob    Operation = "CANCEL_JOB"
)

var (
	ErrDisabled         = errors.New("policy: contribution disabled")
	ErrUntrustedGateway = errors.New("policy: untrusted gateway")
	ErrUnknownOp        = errors.New("policy: unknown operation")
	ErrBadDigest        = errors.New("policy: model must be identified by sha256 digest")
	ErrModelNotAllowed  = errors.New("policy: model not in allowlist")
	ErrTooManyModels    = errors.New("policy: loaded-model cap reached")
	ErrNotLoaded        = errors.New("policy: model not loaded")
	ErrContextTooLarge  = errors.New("policy: context exceeds limit")
	ErrOverloaded       = errors.New("policy: utilization or temperature limit reached")
)

// Policy is the operator-configured local policy. Zero value denies everything.
type Policy struct {
	Enabled          bool
	TrustedGateways  map[string]struct{}
	AllowedDigests   map[string]struct{}
	MaxLoadedModels  int
	MaxContextTokens int
	MaxGPUUtilPct    float64
	MaxTempC         float64
}

// State is the worker's current observed state.
type State struct {
	LoadedDigests map[string]struct{}
	GPUUtilPct    float64
	TempC         float64
}

// Request is an already-authenticated command awaiting policy approval.
type Request struct {
	GatewayID     string
	Op            Operation
	ModelDigest   string
	ContextTokens int
}

func isHexDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// Authorize returns nil only if the request is permitted by policy in the current state.
func (p *Policy) Authorize(r Request, s State) error {
	if !p.Enabled {
		return ErrDisabled
	}
	if _, ok := p.TrustedGateways[r.GatewayID]; !ok {
		return ErrUntrustedGateway
	}
	switch r.Op {
	case OpHealthCheck, OpCancelJob:
		return nil
	case OpLoadModel:
		if !isHexDigest(r.ModelDigest) {
			return ErrBadDigest
		}
		if _, ok := p.AllowedDigests[r.ModelDigest]; !ok {
			return ErrModelNotAllowed
		}
		if _, loaded := s.LoadedDigests[r.ModelDigest]; !loaded && len(s.LoadedDigests) >= p.MaxLoadedModels {
			return ErrTooManyModels
		}
		return nil
	case OpUnloadModel:
		if _, ok := s.LoadedDigests[r.ModelDigest]; !ok {
			return ErrNotLoaded
		}
		return nil
	case OpRunInference:
		if _, ok := s.LoadedDigests[r.ModelDigest]; !ok {
			return ErrNotLoaded
		}
		if r.ContextTokens < 0 || r.ContextTokens > p.MaxContextTokens {
			return ErrContextTooLarge
		}
		if s.GPUUtilPct > p.MaxGPUUtilPct || s.TempC > p.MaxTempC {
			return ErrOverloaded
		}
		return nil
	default:
		// SECURITY: anything outside the closed set (e.g. "EXEC_SHELL") is denied.
		return fmt.Errorf("%w: %q", ErrUnknownOp, string(r.Op))
	}
}
