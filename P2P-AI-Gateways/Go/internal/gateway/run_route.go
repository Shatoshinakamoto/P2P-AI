package gateway

// run_route.go — NR-5 and NR-6: engine policy and ladder routing on agent runs, plus shard stickiness, including "until-solved" (climb the tier
// ladder when the run's tests keep failing) and "ladder-bounce" (also climb back down after tests pass, so easy steps
// return to small, cheap models). Opt-in: only with GATEWAY_ENGINE_ROUTING=auto. Plan: docs/restructure/
// NEXUS-NODES-RESTRUCTURE.md section 3.
//
// How: the run-start request may carry X-P2P-Engine-Policy and X-P2P-Route (untrusted headers, parsed once at start;
// a bad value refuses the start with 400). The parsed choice is kept per run id in runRoutes. Each model call of the
// run (completeOnceEngine) reorders its already-filtered node list: engine policy first (the run counts as an agent
// run for the heaviness score), then the route. Test outcomes the gateway itself reads from the tools host's
// result (is_error of run_tests / test_matrix) move the run's rung.
//
// Route values for runs (in addition to climb-up, climb-down and custom:..., route_ladder.go):
//   until-solved[:TIER,TIER...]   start at the first rung; after agentClimbAfter failing test results in a row,
//                                 climb one rung; stay on the top rung (the run's step, tool and time budgets end it)
//   ladder-bounce[:TIER,TIER...]  like until-solved, and climb one rung DOWN after a passing test result
//   until-solved-index[:TIER,...] P11-4 (ladder_index.go): after each test result move to the rung with the lowest
//                                 expected cost per success (Bayesian easy/hard posterior); may climb several rungs or
//                                 come back down. Opt-in and experimental: its priors are not fitted to real runs yet.
//   climb-best[:TIER,...]         ADR-052 (climb_best.go): start each task on the per-class best start rung (Beta
//                                 posteriors from this gateway's own test results), climb like until-solved.
// Without a tier list the ladder is every configured tier, smallest first (GATEWAY_CLUSTERS order).
//
// Security controls:
//   - Ordering only: a rung puts its tier first and keeps every other planned node as failover, so a ladder never
//     narrows the set below what trust, licence and origin filters allowed, and never widens it (NIST AC-4).
//   - The rung moves only on the gateway-validated boolean is_error of a test tool result, never on model or node
//     text (CWE-345 for text, CWE-117).
//   - Bounded state: at most maxRunRoutes entries, each pruned after runRouteTTL or when its run ends (CWE-770).
//   - Events carry the rung's tier name and a fixed reason word only (CWE-532: no prompt text, no node names).
// Dependencies: standard library only.

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	routeUntilSolved  = "until-solved"
	routeLadderBounce = "ladder-bounce"

	// agentClimbAfter failing test results in a row on one rung make the run climb (the first failure gets one
	// repair try on the same rung, the brainstorm "repair before escalate" rule).
	agentClimbAfter = 2
	maxRunRoutes    = 4096
	runRouteTTL     = 48 * time.Hour
)

// runRoute is one run's routing choice and ladder position.
type runRoute struct {
	policy string
	spec   routeSpec // climb-up / climb-down / custom; mode "" when a ladder is used
	ladder []string  // tier names, smallest first; nil = no ladder
	bounce bool
	rung   int
	fails  int
	// P11-4 until-solved-index: priors per rung and failed test results per rung since the last pass (nil otherwise).
	index     *ladderPriors
	rungFails []int
	// ADR-052 climb-best (climb_best.go): the run's task class; best is true for that mode.
	class   string
	best    bool
	created time.Time
}

var (
	runRoutesMu sync.Mutex
	runRoutes   = map[string]*runRoute{}
)

// runIDKey is the context key carrying the run id into completeOnceEngine.
type runIDKey struct{}

// withRunID tags ctx with the agent run id so its model calls can find the run's route.
func withRunID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, runIDKey{}, id)
}

// parseRunRoute parses X-P2P-Route for a run: everything parseRoute accepts plus until-solved / ladder-bounce with an
// optional tier list. tiersInOrder are the configured tiers, smallest first.
func parseRunRoute(v string, tiersInOrder []string) (routeSpec, []string, bool, string) {
	v = strings.TrimSpace(v)
	known := map[string]bool{}
	for _, t := range tiersInOrder {
		known[t] = true
	}
	for _, mode := range []string{routeUntilSolved, routeLadderBounce, routeUntilSolvedIndex, routeClimbBest} {
		if v != mode && !strings.HasPrefix(v, mode+":") {
			continue
		}
		if len(v) > maxRouteHeader {
			return routeSpec{}, nil, false, "X-P2P-Route is too long"
		}
		ladder := append([]string(nil), tiersInOrder...)
		if rest, has := strings.CutPrefix(v, mode+":"); has {
			ladder = nil
			parts := strings.Split(rest, ",")
			if len(parts) > maxRouteSteps {
				return routeSpec{}, nil, false, "X-P2P-Route ladder takes 1 to 8 tiers"
			}
			seen := map[string]bool{}
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if !known[p] || seen[p] {
					return routeSpec{}, nil, false, "X-P2P-Route ladder names an unknown or repeated tier"
				}
				seen[p] = true
				ladder = append(ladder, p)
			}
		}
		if len(ladder) == 0 {
			return routeSpec{}, nil, false, "X-P2P-Route ladder is empty"
		}
		return routeSpec{}, ladder, mode == routeLadderBounce, ""
	}
	spec, msg := parseRoute(v, known)
	return spec, nil, false, msg
}

// tiersInOrder lists the configured tiers, smallest first.
func (r *Registry) tiersInOrder() []string {
	out := make([]string, 0, len(r.Clusters))
	for _, c := range r.Clusters {
		out = append(out, c.Name)
	}
	return out
}

// rememberRunRoute reads the run-start headers and keeps the run's choice. No-op (nil) when engine routing is off or
// the request has neither header. A bad header refuses the start (400).
func (g *Gateway) rememberRunRoute(id string, r *http.Request) *apiErr {
	if !g.Cfg.Fabric.engineRoutingOn() || r == nil {
		return nil
	}
	policy, ok := parseEnginePolicy(r.Header.Get("X-P2P-Engine-Policy"))
	if !ok {
		return newErr(400, "X-P2P-Engine-Policy must be auto, ollama, nexus, nexus-proxy, nexus-native, nexus-slice or mixed", "invalid_request")
	}
	spec, ladder, bounce, msg := parseRunRoute(r.Header.Get("X-P2P-Route"), g.Reg.tiersInOrder())
	if msg != "" {
		return newErr(400, msg, "invalid_request")
	}
	if policy == "" && spec.mode == "" && ladder == nil {
		return nil
	}
	now := time.Now()
	runRoutesMu.Lock()
	defer runRoutesMu.Unlock()
	for k, v := range runRoutes { // SECURITY: bounded map; stale entries pruned (CWE-770)
		if now.Sub(v.created) > runRouteTTL {
			delete(runRoutes, k)
		}
	}
	if len(runRoutes) >= maxRunRoutes {
		return newErr(503, "too many routed agent runs; retry shortly", "busy")
	}
	rr := &runRoute{policy: policy, spec: spec, ladder: ladder, bounce: bounce, created: now}
	if v := strings.TrimSpace(r.Header.Get("X-P2P-Route")); ladder != nil &&
		(v == routeUntilSolvedIndex || strings.HasPrefix(v, routeUntilSolvedIndex+":")) {
		pri := defaultLadderPriors(len(ladder))
		rr.index, rr.rungFails = &pri, make([]int, len(ladder))
		rr.rung = indexRung(pri, rr.rungFails)
	}
	if v := strings.TrimSpace(r.Header.Get("X-P2P-Route")); ladder != nil &&
		(v == routeClimbBest || strings.HasPrefix(v, routeClimbBest+":")) {
		class, ok := parseTaskClass(r.Header.Get("X-P2P-Task-Class"))
		if !ok { // SECURITY: closed menu; the refusal holds no header text (CWE-20, CWE-117)
			return newErr(400, "X-P2P-Task-Class must be code, test, docs, research or tool_call", "invalid_request")
		}
		rr.best, rr.class = true, class
		rr.rung = climbBestStart(class, ladder)
	}
	runRoutes[id] = rr
	return nil
}

// forgetRunRoute drops a finished run's entry.
func forgetRunRoute(id string) {
	forgetRunNode(id)     // P11-2 affinity state ends with the run too (run_affinity.go)
	forgetRunLastTool(id) // P11-5 last-tool note (phase_routing.go)
	runRoutesMu.Lock()
	delete(runRoutes, id)
	runRoutesMu.Unlock()
	forgetRunProject(id)
	runHomesMu.Lock()
	delete(runHomes, id)
	runHomesMu.Unlock()
}

// runRouteOf returns a copy of the run's route, or nil.
func runRouteOf(id string) *runRoute {
	runRoutesMu.Lock()
	defer runRoutesMu.Unlock()
	if rr := runRoutes[id]; rr != nil {
		c := *rr
		c.rungFails = append([]int(nil), rr.rungFails...) // the copy must not share the counters (data race)
		return &c
	}
	return nil
}

// applyRunRoute reorders finals for a model call of an agent run (ctx carries the run id). Two independent,
// opt-in steps, both ordering only:
//   - GATEWAY_ENGINE_ROUTING=auto and the run has a route: engine policy, then ladder rung or route (NR-5).
//   - GATEWAY_AUTO_CLUSTERS on: shard stickiness (NR-6). The run's first model call fixes a home shard (the shard of
//     the first-ranked node); later calls put that shard's nodes first inside their tier, so prefix KV caches and
//     workspace copies stay warm. Nothing is dropped; a gone shard simply matches no node.
//
// No-op for calls that are not agent runs. tools is the number of tool definitions of the call.
func (g *Gateway) applyRunRoute(ctx context.Context, finals []*Node, promptTokens, tools int) []*Node {
	if len(finals) == 0 {
		return finals
	}
	id, _ := ctx.Value(runIDKey{}).(string)
	if id == "" {
		return finals
	}
	if g.Cfg.Fabric.engineRoutingOn() {
		if rr := runRouteOf(id); rr != nil {
			finals, _ = applyEnginePolicy(finals, rr.policy, requestFeatures{PromptTokens: promptTokens, Tools: tools, AgentRun: true})
			if rr.ladder != nil {
				finals = orderByRung(finals, rr.ladder, rr.rung)
			} else {
				finals = applyRoute(finals, rr.spec, g.Reg.TierIndex())
			}
		}
	}
	if g.Cfg.Fabric.autoClustersOn() {
		finals = g.stickToHomeShard(id, finals)
	}
	// P11-5 / P11-7 (phase_routing.go): decode hints, before affinity so a warm prompt cache still wins.
	finals = g.phaseRouteRun(ctx, finals, promptTokens, tools)
	// P11-2 (run_affinity.go): the node holding the run's prompt prefix goes first inside its tier while it is free.
	// Applied last, so it refines the shard and rung order above and never overrides a tier choice.
	return g.stickToRunNode(id, finals)
}

var (
	runHomesMu sync.Mutex
	runHomes   = map[string]runHome{}
)

type runHome struct {
	shard   string
	created time.Time
}

// stickToHomeShard implements NR-6 run stickiness (brainstorm/05 section 4). Shard labels are read under the
// registry lock (they are written by the shard book under it).
func (g *Gateway) stickToHomeShard(id string, finals []*Node) []*Node {
	g.Reg.mu.Lock()
	shards := make(map[*Node]string, len(finals))
	for _, n := range finals {
		shards[n] = n.Shard
	}
	g.Reg.mu.Unlock()
	runHomesMu.Lock()
	home, ok := runHomes[id]
	if !ok {
		now := time.Now()
		for k, v := range runHomes { // SECURITY: bounded, pruned map (CWE-770)
			if now.Sub(v.created) > runRouteTTL {
				delete(runHomes, k)
			}
		}
		if s := shards[finals[0]]; s != "" && len(runHomes) < maxRunRoutes {
			home = runHome{shard: s, created: now}
			runHomes[id] = home
			noteProjectHome(id, s) // NR-6 part 2: the project's copy follows its run (tools_pairing.go)
		}
	}
	runHomesMu.Unlock()
	if home.shard == "" {
		return finals
	}
	return reorderInTiers(finals, func(n *Node) int {
		if shards[n] == home.shard {
			return 0
		}
		return 1
	})
}

// orderByRung puts nodes of the current rung's tier first, then higher rungs (ascending), then lower rungs
// (descending), then nodes of tiers outside the ladder. Stable inside each group. Never drops a node.
func orderByRung(finals []*Node, ladder []string, rung int) []*Node {
	pos := map[string]int{}
	for i, t := range ladder {
		pos[t] = i
	}
	key := func(n *Node) int {
		p, in := pos[n.Cluster]
		switch {
		case !in:
			return 3 * len(ladder)
		case p == rung:
			return 0
		case p > rung:
			return p - rung // 1.. for higher rungs, nearest first
		}
		return len(ladder) + (rung - p) // lower rungs after every higher one, nearest first
	}
	out := append([]*Node(nil), finals...)
	sort.SliceStable(out, func(i, j int) bool { return key(out[i]) < key(out[j]) })
	return out
}

// noteRunTestOutcome moves the run's rung after a test tool result. failed is the gateway-validated is_error of the
// result. Returns the tier climbed to or from and the direction ("up", "down", ""), for the run's event log.
func noteRunTestOutcome(id, tool string, failed bool) (tier, dir string) {
	if tool != "run_tests" && tool != "test_matrix" {
		return "", ""
	}
	runRoutesMu.Lock()
	defer runRoutesMu.Unlock()
	rr := runRoutes[id]
	if rr == nil || rr.ladder == nil {
		return "", ""
	}
	if rr.index != nil {
		return rr.noteIndexOutcome(failed)
	}
	if rr.best {
		return rr.noteClimbBestRun(failed)
	}
	if failed {
		rr.fails++
		if rr.fails >= agentClimbAfter && rr.rung < len(rr.ladder)-1 {
			rr.rung++
			rr.fails = 0
			return rr.ladder[rr.rung], "up"
		}
		return "", ""
	}
	rr.fails = 0
	if rr.bounce && rr.rung > 0 {
		rr.rung--
		return rr.ladder[rr.rung], "down"
	}
	return "", ""
}

// noteIndexOutcome is the P11-4 rule (ladder_index.go): count the result on the current rung (a pass resets every
// count, it ends one sub-task), then move to the rung with the lowest expected cost per success. Caller holds
// runRoutesMu.
func (rr *runRoute) noteIndexOutcome(failed bool) (tier, dir string) {
	if failed {
		if rr.rungFails[rr.rung] < maxIndexFails {
			rr.rungFails[rr.rung]++
		}
	} else {
		clear(rr.rungFails)
	}
	next := indexRung(*rr.index, rr.rungFails)
	switch {
	case next > rr.rung:
		dir = "up"
	case next < rr.rung:
		dir = "down"
	default:
		return "", ""
	}
	rr.rung = next
	return rr.ladder[next], dir
}
