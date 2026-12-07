package gateway

// engine_replay.go — NR-14 part 2: offline replay of a request trace against a described fleet, to compare engine
// routing off with auto (and with other heavy/light thresholds) before auto becomes a default (brainstorm/04 NX-2,
// Brainstormed.md EV-1). Input: the shadow trace (engine_shadow.go) or any JSONL in the same shape, and a fleet file
// with each node's engine pool, slots and measured speeds. Output: wait and latency percentiles per policy, how much
// heavy work landed on NEXUS and light work on Ollama, and an EV-1 threshold proposal checked on a held-out part of
// the trace. Used by cmd/engine-replay; never on the request path.
//
// The model is deliberately simple and says so in its output: one global FIFO queue; a request starts on the first
// node in the policy's order that has a free slot, else it waits and takes the next slot that frees; service time is
// prompt / prefill + output / decode with the chosen lane's measured speeds; a NEXUS lane may save a configured
// share of a tool-bearing prompt (ToolCards) only when the fleet file sets it. Nothing is invented: every speed and
// saving comes from the fleet file.
//
// Security (EV-1 guardrails): the evaluator, the trace and the acceptance rule are fixed inputs the proposer cannot
// edit; a proposal must win on the held-out tail of the trace, not only on the part it was tuned on; the result is a
// proposal for a person to review, never applied automatically (ADR-022). Inputs are bounded (CWE-400): at most
// 1,000,000 trace lines, 1,024 nodes, 256 slots per node, and every number range-checked (CWE-20).
// Dependencies: Go standard library only.

import (
	"bufio"
	"container/heap"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
)

const (
	replayMaxLines = 1_000_000
	replayMaxNodes = 1024
	replayMaxSlots = 256
)

// ReplaySpeed is one lane's measured speed in tokens per second.
type ReplaySpeed struct {
	PrefillTPS float64 `json:"prefill_tps"`
	DecodeTPS  float64 `json:"decode_tps"`
}

// ReplayNode is one node of the fleet file.
type ReplayNode struct {
	Name   string       `json:"name"`
	Tier   string       `json:"tier"`
	Pool   string       `json:"pool"` // ollama | nexus | mixed
	Slots  int          `json:"slots"`
	Ollama *ReplaySpeed `json:"ollama,omitempty"` // required for ollama and mixed
	Nexus  *ReplaySpeed `json:"nexus,omitempty"`  // required for nexus and mixed
}

// ReplayFleet is the fleet file.
type ReplayFleet struct {
	Nodes []ReplayNode `json:"nodes"`
	// ToolPromptSaving is the measured share of a tool-bearing prompt a NEXUS lane does not process (0..0.9,
	// default 0). Set it only from a measurement (for example ADR-038 E2).
	ToolPromptSaving float64 `json:"tool_prompt_saving"`
	// OutTokens is the output length used when a trace line has none (default 256).
	OutTokens int `json:"out_tokens"`
}

// ReplayRequest is one trace line (the shadow trace plus optional fields a hand-made trace may add).
type ReplayRequest struct {
	AtMs          int64 `json:"at_ms"`
	PromptTokens  int   `json:"prompt_tokens"`
	Tools         int   `json:"tools"`
	ContextTokens int   `json:"context_tokens"`
	OutTokens     int   `json:"out_tokens"`
	AgentRun      bool  `json:"agent_run"`
	Steering      bool  `json:"steering"`
}

// ReplayResult is one policy's outcome.
type ReplayResult struct {
	Policy        string  `json:"policy"`
	HeavyAt       float64 `json:"heavy_at,omitempty"`
	LightAt       float64 `json:"light_at,omitempty"`
	Requests      int     `json:"requests"`
	WaitP50Ms     float64 `json:"wait_p50_ms"`
	WaitP95Ms     float64 `json:"wait_p95_ms"`
	LatencyP50Ms  float64 `json:"latency_p50_ms"`
	LatencyP95Ms  float64 `json:"latency_p95_ms"`
	LatencyMeanMs float64 `json:"latency_mean_ms"`
	HeavyOnNexus  float64 `json:"heavy_on_nexus"` // share of heavy requests served by a NEXUS lane
	LightOnOllama float64 `json:"light_on_ollama"`
}

// ParseReplayFleet reads and checks a fleet file.
func ParseReplayFleet(r io.Reader) (*ReplayFleet, error) {
	dec := json.NewDecoder(io.LimitReader(r, 4<<20))
	dec.DisallowUnknownFields() // SECURITY: closed shape (CWE-20)
	var f ReplayFleet
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("fleet file: %w", err)
	}
	if len(f.Nodes) == 0 || len(f.Nodes) > replayMaxNodes {
		return nil, errors.New("fleet file: 1..1024 nodes")
	}
	if !(f.ToolPromptSaving >= 0 && f.ToolPromptSaving <= 0.9) {
		return nil, errors.New("fleet file: tool_prompt_saving must be 0..0.9")
	}
	if f.OutTokens == 0 {
		f.OutTokens = 256
	}
	if f.OutTokens < 1 || f.OutTokens > 1_000_000 {
		return nil, errors.New("fleet file: out_tokens must be 1..1000000")
	}
	okSpeed := func(s *ReplaySpeed) bool {
		return s != nil && s.PrefillTPS > 0 && s.PrefillTPS <= 1e7 && s.DecodeTPS > 0 && s.DecodeTPS <= 1e6
	}
	for i, n := range f.Nodes {
		bad := n.Slots < 1 || n.Slots > replayMaxSlots || len(n.Name) > 64 || len(n.Tier) > 32
		switch n.Pool {
		case poolOllama:
			bad = bad || !okSpeed(n.Ollama)
		case poolNexus:
			bad = bad || !okSpeed(n.Nexus)
		case poolMixed:
			bad = bad || !okSpeed(n.Ollama) || !okSpeed(n.Nexus)
		default:
			bad = true
		}
		if bad {
			return nil, fmt.Errorf("fleet file: node %d needs pool ollama|nexus|mixed, slots 1..256 and the speeds of its lanes", i)
		}
	}
	return &f, nil
}

// ParseReplayTrace reads JSONL trace lines, sorted by arrival afterwards.
func ParseReplayTrace(r io.Reader) ([]ReplayRequest, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 64<<10)
	var out []ReplayRequest
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		if len(out) >= replayMaxLines {
			return nil, errors.New("trace: more than 1,000,000 lines")
		}
		var q ReplayRequest
		if err := json.Unmarshal(line, &q); err != nil {
			return nil, fmt.Errorf("trace line %d: %w", len(out)+1, err)
		}
		if q.AtMs < 0 || q.PromptTokens < 0 || q.PromptTokens > 10_000_000 || q.Tools < 0 || q.Tools > 1024 ||
			q.OutTokens < 0 || q.OutTokens > 1_000_000 || q.ContextTokens < 0 {
			return nil, fmt.Errorf("trace line %d: a number is out of range", len(out)+1)
		}
		out = append(out, q)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].AtMs < out[j].AtMs })
	return out, nil
}

// replayPolicy decides a request's class and the node order.
type replayPolicy struct {
	name             string
	auto             bool
	fit              bool // NR-15: order each tier by predicted completion time from the fleet's measured speeds
	heavyAt, lightAt float64
}

func (p replayPolicy) class(q ReplayRequest) string {
	h := heaviness(requestFeatures{PromptTokens: q.PromptTokens, Tools: q.Tools, AgentRun: q.AgentRun,
		NeedsSteering: q.Steering, ContextTokens: q.ContextTokens})
	switch {
	case h >= p.heavyAt:
		return classHeavy
	case h <= p.lightAt:
		return classLight
	}
	return classNeutral
}

// finishEvent frees a slot on node at t.
type finishEvent struct {
	t    float64
	node int
}
type finishHeap []finishEvent

func (h finishHeap) Len() int           { return len(h) }
func (h finishHeap) Less(i, j int) bool { return h[i].t < h[j].t }
func (h finishHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *finishHeap) Push(x any)        { *h = append(*h, x.(finishEvent)) }
func (h *finishHeap) Pop() any          { o := *h; x := o[len(o)-1]; *h = o[:len(o)-1]; return x }

// replayOnce runs one policy over trace on fleet.
func replayOnce(trace []ReplayRequest, f *ReplayFleet, p replayPolicy) ReplayResult {
	// Real Node values so the gateway's own ordering code (reorderInTiers, nexusRank, ollamaRank) is what runs.
	nodes := make([]*Node, len(f.Nodes))
	index := map[*Node]int{}
	for i, rn := range f.Nodes {
		var lanes []EngineLane
		switch rn.Pool {
		case poolOllama:
			lanes = []EngineLane{{Kind: laneOllama}}
		case poolNexus:
			lanes = []EngineLane{{Kind: laneNexusNative}}
		case poolMixed:
			lanes = []EngineLane{{Kind: laneOllama}, {Kind: laneNexusNative}}
		}
		nodes[i] = &Node{Name: rn.Name, Cluster: rn.Tier, Lanes: lanes}
		index[nodes[i]] = i
	}
	free := make([]int, len(nodes))
	for i := range nodes {
		free[i] = f.Nodes[i].Slots
	}
	var fin finishHeap
	var waits, lats []float64
	heavy, heavyNexus, light, lightOllama := 0, 0, 0, 0

	// base is the scheduler stand-in: tier order as given, then most free slots first, then name.
	base := func() []*Node {
		out := append([]*Node(nil), nodes...)
		sort.SliceStable(out, func(a, b int) bool {
			ia, ib := index[out[a]], index[out[b]]
			if out[a].Cluster != out[b].Cluster {
				return false // tiers keep the fleet file's order
			}
			if free[ia] != free[ib] {
				return free[ia] > free[ib]
			}
			return out[a].Name < out[b].Name
		})
		return out
	}
	// svcOn is the service time of q on node i (ms) and whether it would use the NEXUS lane.
	svcOn := func(q ReplayRequest, cls string, i int) (float64, bool) {
		rn := f.Nodes[i]
		useNexus := rn.Pool == poolNexus || (rn.Pool == poolMixed && cls == classHeavy)
		sp, prompt := rn.Ollama, float64(q.PromptTokens)
		if useNexus {
			sp = rn.Nexus
			if q.Tools > 0 {
				prompt *= 1 - f.ToolPromptSaving
			}
		}
		out := q.OutTokens
		if out == 0 {
			out = f.OutTokens
		}
		return 1000 * (prompt/sp.PrefillTPS + float64(out)/sp.DecodeTPS), useNexus
	}
	start := func(q ReplayRequest, cls string, at, arrived float64) bool {
		order := base()
		if p.fit {
			// fit_routing.go's rule with the fleet's measured speeds: predicted time, slots in use as the wait term.
			ts := map[*Node]float64{}
			for _, n := range order {
				i := index[n]
				s, _ := svcOn(q, cls, i)
				ts[n] = s * (1 + float64(f.Nodes[i].Slots-free[i])/float64(f.Nodes[i].Slots))
			}
			for a := 0; a < len(order); {
				b := a + 1
				for b < len(order) && order[b].Cluster == order[a].Cluster {
					b++
				}
				tier := order[a:b]
				sort.SliceStable(tier, func(x, y int) bool { return ts[tier[x]] < ts[tier[y]] })
				a = b
			}
		}
		if p.auto {
			switch cls {
			case classHeavy:
				order = reorderInTiers(order, nexusRank)
			case classLight:
				order = reorderInTiers(order, ollamaRank)
			}
		}
		for _, n := range order {
			i := index[n]
			if free[i] == 0 {
				continue
			}
			svc, useNexus := svcOn(q, cls, i)
			free[i]--
			heap.Push(&fin, finishEvent{t: at + svc, node: i})
			waits = append(waits, at-arrived)
			lats = append(lats, at-arrived+svc)
			switch cls {
			case classHeavy:
				heavy++
				if useNexus {
					heavyNexus++
				}
			case classLight:
				light++
				if !useNexus {
					lightOllama++
				}
			}
			return true
		}
		return false
	}
	type waiting struct {
		q   ReplayRequest
		cls string
		at  float64
	}
	var queue []waiting
	drain := func(until float64) {
		for fin.Len() > 0 && fin[0].t <= until {
			e := heap.Pop(&fin).(finishEvent)
			free[e.node]++
			for len(queue) > 0 && start(queue[0].q, queue[0].cls, e.t, queue[0].at) {
				queue = queue[1:]
			}
		}
	}
	for _, q := range trace {
		at := float64(q.AtMs)
		drain(at)
		cls := p.class(q)
		if len(queue) > 0 || !start(q, cls, at, at) {
			queue = append(queue, waiting{q: q, cls: cls, at: at})
		}
	}
	drain(math.Inf(1))
	res := ReplayResult{Policy: p.name, Requests: len(trace)}
	if p.auto {
		res.HeavyAt, res.LightAt = p.heavyAt, p.lightAt
	}
	res.WaitP50Ms, res.WaitP95Ms = pct(waits, 0.50), pct(waits, 0.95)
	res.LatencyP50Ms, res.LatencyP95Ms = pct(lats, 0.50), pct(lats, 0.95)
	sum := 0.0
	for _, l := range lats {
		sum += l
	}
	if len(lats) > 0 {
		res.LatencyMeanMs = sum / float64(len(lats))
	}
	if heavy > 0 {
		res.HeavyOnNexus = float64(heavyNexus) / float64(heavy)
	}
	if light > 0 {
		res.LightOnOllama = float64(lightOllama) / float64(light)
	}
	return res
}

// pct is the nearest-rank percentile of xs (0 for none).
func pct(xs []float64, q float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	i := int(math.Ceil(q*float64(len(s)))) - 1
	return s[max(0, min(i, len(s)-1))]
}

// ReplayReport compares off, auto with today's thresholds, and the EV-1 proposal.
type ReplayReport struct {
	Model    string         `json:"model"`
	Off      ReplayResult   `json:"off"`
	Auto     ReplayResult   `json:"auto"`
	Fit      ReplayResult   `json:"fit"`                // NR-15: predicted completion time from measured speeds
	Proposal *ReplayResult  `json:"proposal,omitempty"` // held-out result of the best thresholds on the tuning part
	Verdict  string         `json:"verdict"`
	Holdout  []ReplayResult `json:"holdout"` // off and auto on the held-out tail, for the comparison
}

// RunEngineReplay replays trace on fleet for off and auto, then tunes the two thresholds on the first 70 % of the
// trace and checks the best pair on the last 30 %. The proposal is reported only when it beats today's thresholds
// on the held-out tail by at least 5 % on p95 latency; it is never applied (EV-1 guardrail, ADR-022).
func RunEngineReplay(trace []ReplayRequest, f *ReplayFleet) ReplayReport {
	off := replayPolicy{name: "off"}
	auto := replayPolicy{name: "auto", auto: true, heavyAt: heavyAt, lightAt: lightAt}
	rep := ReplayReport{Model: "one FIFO queue; first free slot in policy order; service = prompt/prefill + output/decode " +
		"from the fleet file; see engine_replay.go", Off: replayOnce(trace, f, off), Auto: replayOnce(trace, f, auto),
		Fit: replayOnce(trace, f, replayPolicy{name: "fit", fit: true, heavyAt: heavyAt, lightAt: lightAt})}
	cut := len(trace) * 7 / 10
	tune, hold := trace[:cut], trace[cut:]
	if len(tune) < 20 || len(hold) < 10 {
		rep.Verdict = "trace too short for a held-out check (need 30+ requests); no proposal"
		return rep
	}
	baseHold := replayOnce(hold, f, auto)
	rep.Holdout = []ReplayResult{replayOnce(hold, f, off), baseHold}
	best, bestP95 := auto, replayOnce(tune, f, auto).LatencyP95Ms
	for ha := 0.30; ha <= 0.701; ha += 0.05 {
		for la := 0.10; la <= ha-0.049; la += 0.05 {
			c := replayPolicy{name: "proposal", auto: true, heavyAt: math.Round(ha*100) / 100, lightAt: math.Round(la*100) / 100}
			if r := replayOnce(tune, f, c); r.LatencyP95Ms < bestP95 {
				best, bestP95 = c, r.LatencyP95Ms
			}
		}
	}
	if best == auto {
		rep.Verdict = "keep today's thresholds: no pair did better on the tuning part"
		return rep
	}
	ph := replayOnce(hold, f, best)
	rep.Proposal = &ph
	if ph.LatencyP95Ms <= 0.95*baseHold.LatencyP95Ms {
		rep.Verdict = fmt.Sprintf("propose heavy_at %.2f, light_at %.2f for review: p95 latency %.0f ms vs %.0f ms on the held-out tail",
			best.heavyAt, best.lightAt, ph.LatencyP95Ms, baseHold.LatencyP95Ms)
	} else {
		rep.Verdict = "keep today's thresholds: the tuned pair did not win by 5 % on the held-out tail"
	}
	return rep
}
