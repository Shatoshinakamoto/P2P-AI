// Package scheduler chooses which worker should run a job.
//
// Purpose: capability-based placement with model affinity (PDF sections 4, 5, 22) and the
// per-worker loaded-model cap. Pure, deterministic, dependency-free logic so it is easy to test.
//
// Trust boundary: Worker structs are built from worker-reported data and are UNTRUSTED hints.
// Placement is advisory -- the worker re-checks its own policy (ADR-006), so a lying worker can at
// worst receive work it will refuse, and a compromised gateway cannot force a worker past policy.
//
// Security: CWE-770 (respect MaxLoadedModels / VRAM), deny-by-default eligibility,
// deterministic tie-breaking (no nondeterministic placement an attacker could steer).
//
// STATUS: written without a Go toolchain in the authoring sandbox; run `go vet ./... && go test ./...`.
package scheduler

import (
	"errors"
	"sort"
)

// LoadedModel is a model currently resident on a worker, identified by digest (ADR-005).
type LoadedModel struct {
	Digest    string
	VRAMBytes uint64
}

// Worker is the scheduler's view of one peer.
type Worker struct {
	ID              string
	Online          bool
	Backend         string // "cuda", "cpu", ...
	FreeVRAMBytes   uint64
	FreeRAMBytes    uint64
	MaxLoadedModels int
	Loaded          []LoadedModel
	AllowedDigests  map[string]struct{} // worker's advertised allowlist; empty means "none allowed"
	TokensPerSecond float64
	LatencyMs       float64
	QueueDepth      int
}

// Job describes the requirements of one inference request.
type Job struct {
	ID             string
	ModelDigest    string
	ModelVRAMBytes uint64
	MinRAMBytes    uint64
	Backend        string
}

// Placement is the scheduler's decision.
type Placement struct {
	WorkerID    string
	NeedsLoad   bool
	EvictDigest string // non-empty if a loaded model must be unloaded first
	Score       float64
}

// ErrNoWorker is returned when no worker is eligible.
var ErrNoWorker = errors.New("scheduler: no eligible worker")

// ErrInvalidJob is returned for malformed jobs.
var ErrInvalidJob = errors.New("scheduler: invalid job")

const (
	loadPenalty  = 200.0 // cost of loading a model (affinity: loaded workers win)
	evictPenalty = 50.0
	latencyCost  = 0.5
	queueCost    = 5.0
)

// Place returns the best placement for job among workers, or ErrNoWorker.
func Place(job Job, workers []Worker) (Placement, error) {
	if job.ModelDigest == "" || job.ModelVRAMBytes == 0 {
		return Placement{}, ErrInvalidJob
	}
	var best *Placement
	for i := range workers {
		p, ok := evaluate(job, &workers[i])
		if !ok {
			continue
		}
		if best == nil || p.Score > best.Score || (p.Score == best.Score && p.WorkerID < best.WorkerID) {
			cp := p
			best = &cp
		}
	}
	if best == nil {
		return Placement{}, ErrNoWorker
	}
	return *best, nil
}

func evaluate(job Job, w *Worker) (Placement, bool) {
	// Deny-by-default eligibility filters.
	if !w.Online || w.Backend != job.Backend || w.FreeRAMBytes < job.MinRAMBytes {
		return Placement{}, false
	}
	if _, allowed := w.AllowedDigests[job.ModelDigest]; !allowed {
		return Placement{}, false
	}
	p := Placement{WorkerID: w.ID}
	score := w.TokensPerSecond - latencyCost*w.LatencyMs - queueCost*float64(w.QueueDepth)
	for _, m := range w.Loaded {
		if m.Digest == job.ModelDigest { // model affinity: no load penalty
			p.Score = score
			return p, true
		}
	}
	p.NeedsLoad = true
	score -= loadPenalty
	needEvict := len(w.Loaded) >= w.MaxLoadedModels || w.FreeVRAMBytes < job.ModelVRAMBytes
	if needEvict {
		victim, ok := pickVictim(w, job.ModelVRAMBytes)
		if !ok {
			return Placement{}, false
		}
		p.EvictDigest = victim
		score -= evictPenalty
	}
	p.Score = score
	return p, true
}

// pickVictim chooses the smallest loaded model whose eviction makes the job fit.
func pickVictim(w *Worker, need uint64) (string, bool) {
	cands := make([]LoadedModel, 0, len(w.Loaded))
	for _, m := range w.Loaded {
		if w.FreeVRAMBytes+m.VRAMBytes >= need { // sum of two real VRAM figures; no overflow in practice
			cands = append(cands, m)
		}
	}
	if len(cands) == 0 {
		return "", false
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].VRAMBytes != cands[j].VRAMBytes {
			return cands[i].VRAMBytes < cands[j].VRAMBytes
		}
		return cands[i].Digest < cands[j].Digest
	})
	return cands[0].Digest, true
}
