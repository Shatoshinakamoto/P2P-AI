package gateway

// run_bonus.go — P11-8: a credit bonus for agent runs that end solved, split over the roles that did the work.
//
// Problem (brainstorm pass 11, finding F5): credits.go pays contributors only for model tokens, so a tools-only node
// (sandbox, tests, files) earns nothing, and a small model that drafted most of a run is paid only for its volume,
// not for how much it helped the run get solved. Pass 11 computed the Shapley values of a three-role coalition
// (small model, top-tier model, tools node) for a solved run: about 21 %, 63 % and 16 %
// (arena-nexus-engine P2P-AI/09-agent-locality-exact-decoding-escalation-and-credit.md, tools/runtime_levers.py
// credit_table). P11-8 pays that split as an opt-in bonus pool on solved runs (off by default).
//
// How:
//   - While a run works, the gateway notes, per contributor, the model tokens it credited (with the tier of the
//     node that served them) and the successful tool calls each tools node ran (noteRunModelTokens,
//     noteRunToolCall). Only contributors named in an admin's node approval count (contributorOf, approvalOf).
//   - The run is "solved" when it ends completed and its last run_tests / test_matrix result passed (the
//     gateway-validated is_error boolean, noteRunTestResult).
//   - Then pool = GATEWAY_CREDITS_SOLVED_BONUS_PCT % of the run's credited model tokens. The roles present split it
//     in the ratio 21 : 63 : 16 (absent roles drop out and the rest is renormalised). "Top tier" is the highest
//     configured tier that served the run; every lower tier counts as "small". Inside a role the share follows
//     tokens (models) or successful calls (tools). Integer tokens, rounded down.
//   - Each grant goes into the ledger as pending credit (creditLedger.bonus): same holding period, voided by a
//     strike against that node, spendable only on this gateway, no money.
//
// Security controls:
//   - No reward without a record: only approved, attached, non-relayed nodes with a contributor key; the bonus waits
//     out the hold and a failed check voids it (design 5 of docs/public-network.md; NIST SI-4).
//   - CWE-20 / CWE-345: inputs are the already-capped credited token counts (creditTokens) and gateway-validated
//     booleans; nothing a node or model writes decides "solved". The pool can never exceed 50 % of tokens the run
//     already earned (Validate), so a solved run at most adds half again; a busy but unsolved run earns no bonus.
//   - CWE-770: per-run tallies are bounded (maxRunRoutes runs, maxBonusParties parties per run), pruned after
//     runRouteTTL and dropped at run end.
//   - CWE-190: token sums saturate at maxBonusTokens before any multiplication.
// Dependencies: standard library only.

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"
)

const (
	// Shapley shares from pass 11 (small model, top-tier model, tools node).
	bonusShareSmall = 0.213
	bonusShareApex  = 0.625
	bonusShareTools = 0.162
	maxBonusParties = 64
	maxBonusTokens  = int64(1) << 40
)

// bonusParty is one contributor's work on one run in one role.
type bonusParty struct {
	key, node string
	tier      int   // model parties: tier index of the serving node (-1 for tools)
	weight    int64 // tokens (models) or successful calls (tools)
}

// runTally is what one run's contributors did.
type runTally struct {
	parties  map[string]*bonusParty // key|node|role -> party
	tokens   int64                  // credited model tokens of the run, all contributors
	lastTest int8                   // 0 no test result yet, 1 last passed, -1 last failed
	created  time.Time
}

var (
	runTalliesMu sync.Mutex
	runTallies   = map[string]*runTally{}
)

// tallyLocked returns run id's tally, adding one when there is room. Caller holds runTalliesMu.
func tallyLocked(id string) *runTally {
	if t := runTallies[id]; t != nil {
		return t
	}
	now := time.Now()
	for k, v := range runTallies { // SECURITY: bounded, pruned map (CWE-770)
		if now.Sub(v.created) > runRouteTTL {
			delete(runTallies, k)
		}
	}
	if len(runTallies) >= maxRunRoutes {
		return nil
	}
	t := &runTally{parties: map[string]*bonusParty{}, created: now}
	runTallies[id] = t
	return t
}

// addParty adds weight to a party of run id. Caller holds runTalliesMu.
func (t *runTally) addParty(key, node string, tier int, weight int64) {
	pk := key + "|" + node + "|" + map[bool]string{true: "tools", false: "model"}[tier < 0]
	p := t.parties[pk]
	if p == nil {
		if len(t.parties) >= maxBonusParties {
			return // SECURITY: bounded per run (CWE-770); further parties share nothing
		}
		p = &bonusParty{key: key, node: node, tier: tier}
		t.parties[pk] = p
	}
	if tier > p.tier {
		p.tier = tier // a node moved to a higher tier mid-run counts at its highest
	}
	p.weight = min(maxBonusTokens, p.weight+weight)
}

// noteRunModelTokens records that model node n served tokens credited tokens for the agent run in ctx. No-op when
// the bonus is off, outside agent runs, or when n earns no credits.
func (g *Gateway) noteRunModelTokens(ctx context.Context, n *Node, body, res Map, isCheck bool) {
	id, _ := ctx.Value(runIDKey{}).(string)
	if id == "" || isCheck || g.Cfg.CreditsSolvedBonusPct <= 0 {
		return
	}
	key := g.contributorOf(n)
	tokens := creditTokens(body, res)
	if key == "" || tokens <= 0 {
		return
	}
	tier, ok := g.Reg.TierIndex()[n.Cluster]
	if !ok {
		tier = 0 // a node outside the configured tiers counts as small
	}
	runTalliesMu.Lock()
	defer runTalliesMu.Unlock()
	if t := tallyLocked(id); t != nil {
		t.tokens = min(maxBonusTokens, t.tokens+tokens)
		t.addParty(key, n.Name, tier, tokens)
	}
}

// noteRunToolCall records one successful tool call of run id on the tools node peerID (node is its name).
func (g *Gateway) noteRunToolCall(id, peerID, node string) {
	if id == "" || peerID == "" || g.Cfg.CreditsSolvedBonusPct <= 0 || g.credits == nil || g.attach == nil ||
		g.attach.approvals == nil {
		return
	}
	appr, ok := g.attach.approvalOf(peerID)
	if !ok || appr.ContributorKey == "" {
		return
	}
	runTalliesMu.Lock()
	defer runTalliesMu.Unlock()
	if t := tallyLocked(id); t != nil {
		t.addParty(appr.ContributorKey, node, -1, 1)
	}
}

// noteRunTestResult records the gateway-validated outcome of a run_tests / test_matrix call of run id.
func noteRunTestResult(id, tool string, failed bool) {
	if tool != "run_tests" && tool != "test_matrix" {
		return
	}
	runTalliesMu.Lock()
	defer runTalliesMu.Unlock()
	if t := tallyLocked(id); t != nil {
		t.lastTest = map[bool]int8{true: -1, false: 1}[failed]
	}
}

// bonusGrant is one contributor's bonus for one node.
type bonusGrant struct {
	key, node string
	tokens    int64
}

// splitBonus divides pct % of the run's credited tokens over its parties (21:63:16, see the file header).
func splitBonus(t *runTally, pct float64) []bonusGrant {
	if t == nil || t.tokens <= 0 || !(pct > 0 && pct <= 50) || len(t.parties) == 0 {
		return nil
	}
	pool := math.Floor(float64(t.tokens) * pct / 100)
	top := -1
	for _, p := range t.parties {
		if p.tier > top {
			top = p.tier
		}
	}
	role := func(p *bonusParty) int { // 0 small, 1 apex, 2 tools
		switch {
		case p.tier < 0:
			return 2
		case p.tier == top:
			return 1
		}
		return 0
	}
	shares := [3]float64{bonusShareSmall, bonusShareApex, bonusShareTools}
	var weight [3]int64
	for _, p := range t.parties {
		weight[role(p)] += p.weight
	}
	present := 0.0
	for r, w := range weight {
		if w > 0 {
			present += shares[r]
		}
	}
	if present <= 0 {
		return nil
	}
	var out []bonusGrant
	for _, p := range t.parties {
		r := role(p)
		amount := pool * (shares[r] / present) * (float64(p.weight) / float64(weight[r]))
		if v := int64(math.Floor(amount)); v > 0 {
			out = append(out, bonusGrant{key: p.key, node: p.node, tokens: v})
		}
	}
	sort.Slice(out, func(i, j int) bool { // deterministic order for logs and tests
		if out[i].key != out[j].key {
			return out[i].key < out[j].key
		}
		return out[i].node < out[j].node
	})
	return out
}

// settleRunBonus ends run id's tally: when the run is solved (completed, last test passed) and the bonus is on, it
// grants the split as pending credits. Returns the total granted. Always drops the tally.
func (g *Gateway) settleRunBonus(id string, completed bool) int64 {
	runTalliesMu.Lock()
	t := runTallies[id]
	delete(runTallies, id)
	runTalliesMu.Unlock()
	if t == nil || !completed || t.lastTest != 1 || g.credits == nil {
		return 0
	}
	var total int64
	for _, b := range splitBonus(t, g.Cfg.CreditsSolvedBonusPct) {
		g.credits.bonus(b.key, b.node, b.tokens)
		total += b.tokens
	}
	return total
}
