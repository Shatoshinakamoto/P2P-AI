package gateway

// engine_shadow.go — NR-14 part 1: shadow mode for engine routing (brainstorm/04 NX-2, EV-1 guardrail). With
// GATEWAY_ENGINE_ROUTING=shadow every chat request is routed exactly as with the setting off, and the gateway also
// works out what auto would have done: the heavy/light class and which engine pool its first choice would be on. It
// counts how often auto would have changed the first node, and can append one line per request to a trace file
// (GATEWAY_ENGINE_SHADOW_FILE) that the offline replay (engine_replay.go, cmd/engine-replay) reads, so the
// classifier and its thresholds are measured on real traffic before auto becomes anyone's default.
//
// Route: GET /v1/admin/engine/shadow (admin; under /v1/admin so adminGuard checks the key) -> counters.
//
// Security: routing is never changed by shadow mode (the planned list is returned as is, after every trust and
// licence filter, NIST AC-4); the trace holds counts and labels only (token counts, tool count, context size, class,
// engine pools, tier), never prompt text, model names, keys, node ids or client addresses (CWE-532, CWE-359,
// NIST AU-9); the file is opened append-only with mode 0600 and stops growing at 64 MiB (CWE-400); a write error
// turns the file off instead of failing requests (availability first; the counters keep going).
// Dependencies: Go standard library only.

import (
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"time"
)

const engineShadowMaxFile = 64 << 20

// shadowTraceLine is one request in the trace (also the replay input format, engine_replay.go).
type shadowTraceLine struct {
	AtMs          int64   `json:"at_ms"`
	PromptTokens  int     `json:"prompt_tokens"`
	Tools         int     `json:"tools"`
	ContextTokens int     `json:"context_tokens"`
	Heaviness     float64 `json:"h"`
	Class         string  `json:"class"`
	Tier          string  `json:"tier"`
	ActualPool    string  `json:"actual_pool"`
	ShadowPool    string  `json:"shadow_pool"`
	Candidates    int     `json:"candidates"`
}

// engineShadowState holds the counters and the optional trace file.
type engineShadowState struct {
	mu       sync.Mutex
	requests int64
	reorder  int64            // auto would have put another node first
	byClass  map[string]int64 // heavy / light / neutral
	pools    map[string]int64 // "<actual pool> -> <shadow pool>" for the first node
	file     *os.File
	written  int64
	fileOff  string // why the trace file stopped ("" while it runs or when none is set)
}

// engineShadowOn reports whether GATEWAY_ENGINE_ROUTING=shadow.
func (f FabricConfig) engineShadowOn() bool { return f.EngineRouting == "shadow" }

// shadowState returns the gateway's shadow state, opening the trace file on first use.
func (g *Gateway) shadowState() *engineShadowState {
	g.shadowOnce.Do(func() {
		s := &engineShadowState{byClass: map[string]int64{}, pools: map[string]int64{}}
		if p := g.Cfg.Fabric.ShadowFile; p != "" {
			// SECURITY: append-only, owner-only; an existing file keeps its lines (NIST AU-9, CWE-732).
			f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
			if err != nil {
				s.fileOff = "could not open the trace file"
			} else {
				s.file = f
				if st, err := f.Stat(); err == nil {
					s.written = st.Size()
				}
			}
		}
		g.shadow = s
	})
	return g.shadow
}

// engineShadow records what auto would have done with finals. It never changes finals.
func (g *Gateway) engineShadow(c *Canon, finals []*Node) {
	f := featuresOf(c)
	h := heaviness(f)
	shadow, class := applyEnginePolicy(finals, policyAuto, f)
	line := shadowTraceLine{AtMs: time.Now().UnixMilli(), PromptTokens: f.PromptTokens, Tools: f.Tools,
		ContextTokens: f.ContextTokens, Heaviness: h, Class: class, Candidates: len(finals)}
	if len(finals) > 0 {
		line.Tier, line.ActualPool, line.ShadowPool = finals[0].Cluster, finals[0].EnginePool(), shadow[0].EnginePool()
	}
	s := g.shadowState()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	s.byClass[class]++
	if len(finals) > 0 {
		if shadow[0] != finals[0] {
			s.reorder++
		}
		if len(s.pools) < 64 || s.pools[line.ActualPool+" -> "+line.ShadowPool] > 0 {
			s.pools[line.ActualPool+" -> "+line.ShadowPool]++
		}
	}
	if s.file == nil {
		return
	}
	raw, err := json.Marshal(line)
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	if s.written+int64(len(raw)) > engineShadowMaxFile {
		s.stopFileLocked("the trace file reached 64 MiB") // SECURITY: bounded disk use (CWE-400)
		return
	}
	if _, err := s.file.Write(raw); err != nil {
		s.stopFileLocked("a write to the trace file failed")
		return
	}
	s.written += int64(len(raw))
}

// stopFileLocked closes the trace file and records why. Called with s.mu held.
func (s *engineShadowState) stopFileLocked(why string) {
	_ = s.file.Close()
	s.file, s.fileOff = nil, why
}

// closeShadowFile closes the trace file, if one is open, when the gateway stops (Gateway.Close). Later requests keep
// counting but write nothing. Without it the handle stayed open for the life of the process; on Windows an open
// handle also blocks deleting or rotating the file (seen in the PC test run of 2026-12-07).
// SECURITY: releases the OS handle deterministically (CWE-404, CWE-772).
func (g *Gateway) closeShadowFile() {
	s := g.shadow
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file != nil {
		s.stopFileLocked("the gateway stopped")
	}
}

// handleEngineShadow is GET /v1/admin/engine/shadow.
func (g *Gateway) handleEngineShadow(w http.ResponseWriter, r *http.Request) *apiErr {
	if !g.Cfg.Fabric.engineShadowOn() {
		return newErr(404, "engine routing shadow mode is off (GATEWAY_ENGINE_ROUTING=shadow)", "not_found")
	}
	if r.Method != http.MethodGet {
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	s := g.shadowState()
	s.mu.Lock()
	defer s.mu.Unlock()
	byClass, pools := Map{}, Map{}
	for k, v := range s.byClass {
		byClass[k] = v
	}
	for k, v := range s.pools {
		pools[k] = v
	}
	send(w, 200, Map{"requests": s.requests, "would_reorder": s.reorder, "by_class": byClass, "first_pool": pools,
		"trace_file": s.file != nil, "trace_bytes": s.written, "trace_stopped": s.fileOff}, nil)
	return nil
}
