// agent_shortlist.go -- offers a small model only the tools that fit the task at each step of an agent run.
//
// Purpose (docs/features/tool-capability-plan.md, section 3, item 1): a model of a few billion parameters picks
// the wrong tool, or none, more often as the list of tools grows; practitioner guidance is about 6 to 8 tools.
// For a model below agentSmallModelB the run therefore advertises at most GATEWAY_AGENT_TOOL_SHORTLIST tools per
// step (default 8, 0 = off): tools the run has already called, suggest_tools (so the model can ask for more),
// what an Autopilot run needs to finish (a write tool and run_tests), then the best word matches with the task.
//
// Inputs: the run's tools (chosen by the caller, checked at start), the run's user messages and the task text of
// the model's own suggest_tools calls (both untrusted). Output: the tool definitions sent with one model call.
//
// SECURITY: the shortlist changes only what is ADVERTISED. The run's policy (`allowed` in execAgentRun) is the
// same set as before, every call still passes agentToolCall, and a tool outside the run's tools can never be
// listed because the shortlist is a subset of them (NIST AC-3, AC-6; OWASP LLM06). Untrusted text only reorders
// that subset. Work is bounded: at most agentShortlistWords words are kept (CWE-400, CWE-770).
//
// Dependencies: standard library only.
package gateway

import (
	"sort"
	"strings"
)

const (
	// agentSmallModelB: models below this many billion parameters get a shortlist. Unknown sizes (0) count as
	// large, as elsewhere (modelSizeB), so nothing changes for a model the gateway cannot size.
	agentSmallModelB = 8
	// agentShortlistWords bounds the words kept for ranking.
	agentShortlistWords = 128
	// agentShortlistTextBytes bounds the task text read per message.
	agentShortlistTextBytes = 4000
)

// agentShortlistNote is added to the system note of a run with a shortlist that can ask for more tools.
const agentShortlistNote = " Only the tools that fit the task best are listed. If none of them fits, call suggest_tools with a short description of what you need."

// toolWordScore scores a tool against wanted words: 3 for a word of its name, 1 for a word of its description,
// each word once. It returns the score and the matched words.
func toolWordScore(t workspaceTool, want []string) (int, []string) {
	nameWords, descWords := map[string]bool{}, map[string]bool{}
	for _, w := range suggestWords(strings.ReplaceAll(t.Name, "_", " ")) {
		nameWords[w] = true
	}
	for _, w := range suggestWords(t.Desc) {
		descWords[w] = true
	}
	score := 0
	var matched []string
	seen := map[string]bool{}
	for _, w := range want {
		if seen[w] {
			continue
		}
		seen[w] = true
		switch {
		case nameWords[w]:
			score += 3
		case descWords[w]:
			score++
		default:
			continue
		}
		matched = append(matched, w)
	}
	return score, matched
}

// toolShortlist picks which of a run's tools to advertise.
type toolShortlist struct {
	tools []workspaceTool // the run's tools, in the run's order
	limit int             // most tools to advertise
	words []string        // ranking words: the task, then the model's suggest_tools requests
	used  map[string]bool // tools the run has called
	pin   map[string]bool // tools always advertised
	last  string          // names advertised at the previous step, joined (to report changes only)
}

// newToolShortlist returns a shortlist for the run, or nil when all tools are advertised: the feature is off, the
// model is not small (or its size is unknown), or the run has no more tools than the limit.
func (g *Gateway) newToolShortlist(model string, in *agentInput) *toolShortlist {
	limit := g.Cfg.AgentToolShortlist
	if sz := g.modelSizeB(model); limit <= 0 || len(in.tools) <= limit || sz <= 0 || sz >= agentSmallModelB {
		return nil
	}
	s := &toolShortlist{tools: in.tools, limit: limit, used: map[string]bool{}, pin: map[string]bool{}}
	for _, m := range in.messages {
		if role, _ := m["role"].(string); role == "user" {
			s.addWords(contentOf(m))
		}
	}
	writePinned := false
	for _, t := range in.tools {
		switch {
		case t.Name == "suggest_tools":
			s.pin[t.Name] = true
		case in.finishGuard && t.Name == "run_tests":
			s.pin[t.Name] = true
		case in.finishGuard && t.Name == "replace_in_file":
			// The finish guard asks for a change and a test: keep the small-edit tool and the test tool in view.
			s.pin[t.Name], writePinned = true, true
		}
	}
	if in.finishGuard && !writePinned {
		for _, t := range in.tools {
			if t.Write {
				s.pin[t.Name] = true
				break
			}
		}
	}
	return s
}

// addWords adds the words of text to the ranking words, up to agentShortlistWords in total.
func (s *toolShortlist) addWords(text string) {
	text, _ = capUTF8(text, agentShortlistTextBytes)
	for _, w := range suggestWords(text) {
		if len(s.words) >= agentShortlistWords {
			return
		}
		s.words = append(s.words, w)
	}
}

// noteCall records a call the model made: a called tool stays advertised, and the task of a suggest_tools call
// joins the ranking words, so the tools it names appear at the next step.
func (s *toolShortlist) noteCall(c agentCall) {
	if s == nil {
		return
	}
	s.used[c.name] = true
	if c.name == "suggest_tools" {
		if task, isStr := c.args["task"].(string); isStr {
			s.addWords(task)
		}
	}
}

// pick returns the tools to advertise now, in the run's order: pinned and used tools first, then the best word
// matches, then the run's own order, until the limit. Pinned and used tools are kept even past the limit.
func (s *toolShortlist) pick() []workspaceTool {
	keep := map[string]bool{}
	for _, t := range s.tools {
		if s.pin[t.Name] || s.used[t.Name] {
			keep[t.Name] = true
		}
	}
	type scored struct {
		name  string
		score int
		pos   int
	}
	var rest []scored
	for i, t := range s.tools {
		if !keep[t.Name] {
			sc, _ := toolWordScore(t, s.words)
			rest = append(rest, scored{t.Name, sc, i})
		}
	}
	// Best score first; equal scores keep the run's order, so the result is stable.
	sort.SliceStable(rest, func(i, j int) bool {
		if rest[i].score != rest[j].score {
			return rest[i].score > rest[j].score
		}
		return rest[i].pos < rest[j].pos
	})
	for _, r := range rest {
		if len(keep) >= s.limit {
			break
		}
		keep[r.name] = true
	}
	out := make([]workspaceTool, 0, len(keep))
	for _, t := range s.tools {
		if keep[t.Name] {
			out = append(out, t)
		}
	}
	return out
}

// changed reports whether picked differs from the previous step's list, and remembers it.
func (s *toolShortlist) changed(picked []workspaceTool) bool {
	names := make([]string, len(picked))
	for i, t := range picked {
		names[i] = t.Name
	}
	joined := strings.Join(names, ",")
	if joined == s.last {
		return false
	}
	s.last = joined
	return true
}
