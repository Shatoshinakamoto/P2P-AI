package gateway

// context_pool_auto.go -- the agent run option context: {"pool": "auto"} (ADR-020 point 6).
//
// Before the first step the gateway searches the project's context pool with the last user
// message and adds the hits to the conversation as a tool call and its result, exactly as if the
// model had called context_search itself. The hits are project content, so they are marked
// untrusted like every tool result and are never put in a system message (OWASP LLM01).
//
// SECURITY controls: the search runs under the run's own key and the viewer role is re-checked
// (agentAccess); the query is the user's own message cut to 512 bytes; the result passes through
// agentToolContent (size cap, untrusted); nothing is injected when the pool has no index or no
// hit, and a failure never stops the run (the model simply starts without hits). The run's event
// log records the number of hits, never their text (NIST AU-3, CWE-532).

import "context"

const poolAutoHits = 5

// injectPoolContext returns msgs with the pool's hits for the last user message added, or msgs
// unchanged when there is nothing to add.
func (g *Gateway) injectPoolContext(ctx context.Context, run *agentRun, msgs []Map) []Map {
	query := ""
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i]["role"] == "user" {
			query, _ = capUTF8(contentOf(msgs[i]), poolMaxQuery)
			break
		}
	}
	key, pr, _, e := g.agentAccess(ctx, run)
	if e != nil || g.pool == nil || query == "" {
		return msgs
	}
	res, e := g.poolSearch(ctx, key, g.agentTrust(run, key), pr, query, poolAutoHits, "")
	if e != nil {
		return msgs // no index yet (or damaged): the run goes on without hits
	}
	hits, _ := res["hits"].([]Map)
	if len(hits) == 0 {
		return msgs
	}
	args := Map{"query": query, "max_results": poolAutoHits}
	content, _, tooLarge := agentToolContent("context_search", Map{"structured": res})
	if tooLarge {
		return msgs
	}
	g.agents.emit(run.ID, "context.injected", "", Map{"hits": len(hits)}, nil)
	return append(msgs,
		Map{"role": "assistant", "content": "", "tool_calls": []any{Map{"function": Map{"name": "context_search", "arguments": args}}}},
		Map{"role": "tool", "content": content})
}
