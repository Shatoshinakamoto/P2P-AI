package gateway

// tool_stats.go -- counters and a short log of tool calls, for dashboards and for models that
// orchestrate their own tool use (ADR-019). One source for every way a tool is called: the
// project tool route, agent runs and MCP sessions all go through execWorkspaceTool.
//
// What is kept (in memory, since the gateway started; nothing is written to disk): per tool the
// number of calls, successes, tool errors (the tool ran and failed), refusals (the gateway
// refused or the runner failed), approvals (approved, rejected, expired) and the time spent
// (total, maximum); and the last toolStatsRecent calls as (time, tool, outcome, milliseconds,
// source).
//
// SECURITY controls:
//   - Counters only: no arguments, results, paths, project ids or key ids are stored, so the
//     numbers cannot leak project data (CWE-532, CWE-200); the route is admin-only (NIST AC-6).
//   - Bounded memory: tool names come from the compiled tool table (a fixed, small set) and the
//     log is a ring of toolStatsRecent entries (CWE-400).
//   - Safe for concurrent use (one mutex; no call is held up by a reader beyond a copy).
//
// Dependencies: standard library only.

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const toolStatsRecent = 100

type toolCounters struct {
	Calls, OK, ToolErrors, Refused int64
	Approved, Rejected, Expired    int64
	TotalMS, MaxMS                 int64
	LastAt                         int64
}

type toolRecent struct {
	At      int64
	Tool    string
	Outcome string
	MS      int64
	Source  string
}

// toolStats is the zero-value-ready collector held by the Gateway.
type toolStats struct {
	mu     sync.Mutex
	since  int64
	by     map[string]*toolCounters
	recent []toolRecent
	next   int
}

func (s *toolStats) counters(tool string) *toolCounters {
	if s.by == nil {
		s.by = map[string]*toolCounters{}
		s.since = time.Now().Unix()
	}
	c := s.by[tool]
	if c == nil {
		c = &toolCounters{}
		s.by[tool] = c
	}
	return c
}

// toolSource classes the caller by the label execWorkspaceTool gets (never an id).
func toolSource(via string) string {
	switch {
	case via == "":
		return "api"
	case strings.HasPrefix(via, "run_"):
		return "agent_run"
	default:
		return "mcp"
	}
}

// record counts one call. outcome is ok, tool_error or refused.
func (s *toolStats) record(tool, outcome, via string, ms int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.counters(tool)
	c.Calls++
	switch outcome {
	case "ok":
		c.OK++
	case "tool_error":
		c.ToolErrors++
	default:
		c.Refused++
	}
	c.TotalMS += ms
	if ms > c.MaxMS {
		c.MaxMS = ms
	}
	c.LastAt = time.Now().Unix()
	r := toolRecent{At: c.LastAt, Tool: tool, Outcome: outcome, MS: ms, Source: toolSource(via)}
	if len(s.recent) < toolStatsRecent {
		s.recent = append(s.recent, r)
	} else {
		s.recent[s.next] = r
		s.next = (s.next + 1) % toolStatsRecent
	}
}

// approval counts the decision of a write call's approval: approved, rejected or expired.
func (s *toolStats) approval(tool, decision string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.counters(tool)
	switch decision {
	case "approved":
		c.Approved++
	case "rejected":
		c.Rejected++
	case "expired":
		c.Expired++
	}
}

// view is the admin document.
func (s *toolStats) view() Map {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.by))
	for n := range s.by {
		names = append(names, n)
	}
	sort.Strings(names)
	tools := make([]Map, 0, len(names))
	var total, errs, refused int64
	for _, n := range names {
		c := s.by[n]
		avg := int64(0)
		if c.Calls > 0 {
			avg = c.TotalMS / c.Calls
		}
		kit, kind := "", ""
		for _, t := range workspaceTools {
			if t.Name == n {
				kit, kind = t.Toolkit, t.Kind
				break
			}
		}
		tools = append(tools, Map{"tool": n, "toolkit": kit, "kind": kind, "calls": c.Calls, "ok": c.OK, "tool_errors": c.ToolErrors,
			"refused": c.Refused, "approvals": Map{"approved": c.Approved, "rejected": c.Rejected, "expired": c.Expired},
			"total_ms": c.TotalMS, "avg_ms": avg, "max_ms": c.MaxMS, "last_at": c.LastAt})
		total, errs, refused = total+c.Calls, errs+c.ToolErrors, refused+c.Refused
	}
	// The ring is returned oldest first.
	recent := make([]Map, 0, len(s.recent))
	for i := 0; i < len(s.recent); i++ {
		r := s.recent[(s.next+i)%len(s.recent)]
		recent = append(recent, Map{"at": r.At, "tool": r.Tool, "outcome": r.Outcome, "ms": r.MS, "source": r.Source})
	}
	since := s.since
	if since == 0 {
		since = time.Now().Unix()
	}
	return Map{"object": "toolkit.stats", "since": since, "totals": Map{"calls": total, "tool_errors": errs, "refused": refused},
		"tools": tools, "recent": recent}
}

// toolStatsRoute serves GET /v1/toolkits/stats (the caller checked the admin key).
func (g *Gateway) toolStatsRoute(w http.ResponseWriter) *apiErr {
	return ok(w, g.tstats.view())
}
