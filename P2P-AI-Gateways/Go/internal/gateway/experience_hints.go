package gateway

// experience_hints.go -- this gateway's own experience as one fixed-text line in an Autopilot work-run prompt
// (docs/features/network-self-training.md section 2.1c, ADR-023 slice S1b).
//
// Purpose: slice S1 stores what worked (a `recipe`: the tool names of a run that finished its task, in order) and
// what did not (an `antipattern`: the same for a failed run), per task type, environment and model. S1b offers the
// best-supported of each to the next work run of the same kind, so a small model starts from "on this gateway, tasks
// like this one were finished with read_file, replace_in_file, run_tests" instead of from nothing. It is the cheapest
// form of "models learn from each other": no weights change, and it can be switched off at any time.
//
// Inputs: the run's task type (fixed menu, taskTypeOf), the mission's environment label and the run's model (both
// only compared, never copied), the tool names the run is offered, and the local experience store.
// Output: "" or one line of gateway-written text plus the ids of the records it used.
//
// Security controls:
//   - off by default (GATEWAY_EXPERIENCE_HINTS); when off, or when GATEWAY_EXPERIENCE is off, the prompt stays
//     byte-for-byte what it was, so Autopilot eval rounds stay comparable (TestExperienceHintsOffKeepsPromptBytes);
//   - only this gateway's OWN records are read (s.f.Records); foreign records from federation members (s.ff) never
//     reach a prompt (section 2.1b rule; OWASP LLM01, LLM03 data poisoning);
//   - no free text from a record reaches the prompt: the line is a fixed template filled with the task type (fixed
//     menu), counts, and tool names that must each be among the tools this run is offered, so the line names
//     nothing the gateway did not already put in the request (OWASP LLM01; CWE-20 allow-list). Admin `fact` records
//     are not used in this slice;
//   - a record is used only with enough evidence (at least expHintMinEvidence passes, more passes than failures;
//     the reverse for an antipattern) and only when it came from work at or above this run's trust level
//     (origin_trust), so one lucky run or public-node work cannot steer a private run (NIST SI-10, AC-4);
//   - the line is bounded (expMaxToolSteps names) and the whole user message is capped afterwards as before
//     (CWE-770); each use is counted in the record's evidence.used and logged as the run event
//     run.experience_hint with record ids only (NIST AU-2).
// Dependencies: Go standard library only.

import (
	"strconv"
	"strings"
)

// expHintMinEvidence is how many passes (recipe) or failures (antipattern) a record needs before it is offered.
const expHintMinEvidence = 2

// workHint returns the hint line for a work run (starting with a blank line, like toolTip) and the ids of the
// records it names, or ("", nil) when hints are off or nothing qualifies.
//
// taskType must come from taskTypeOf; environment and model are compared with the stored values exactly as
// observeRun stored them (cleanText, 120 bytes); offered are the tool names the run will get; trust is the run's
// required trust level ("private", "trusted" or "public").
func (s *experienceStore) workHint(taskType, environment, model string, offered []string, trust string) (string, []string) {
	if s == nil || !s.g.Cfg.ExperienceHints || !expTaskTypes[taskType] {
		return "", nil
	}
	ok := make(map[string]bool, len(offered))
	for _, n := range offered {
		ok[n] = true
	}
	environment, model = cleanText(environment, 120), cleanText(model, 120)
	need := trustRank(originTrustOf(trust))
	s.mu.Lock()
	defer s.mu.Unlock()
	var best, worst *expRecord
	var bestTools, worstTools []string
	// SECURITY: s.f.Records only, this gateway's own records; foreign records (s.ff) are never read here.
	for _, r := range s.f.Records {
		if r.TaskType != taskType || r.Environment != environment || r.Model != model || trustRank(r.OriginTrust) < need {
			continue
		}
		tools := hintTools(r.Body, ok)
		if tools == nil {
			continue // a tool this run is not offered, or a malformed body: never named
		}
		e := r.Evidence
		switch r.Kind {
		case "recipe":
			if e.Passed >= expHintMinEvidence && e.Passed > e.Failed && (best == nil || r.score() > best.score()) {
				best, bestTools = r, tools
			}
		case "antipattern":
			if e.Failed >= expHintMinEvidence && e.Failed > e.Passed && (worst == nil || worstRank(r) > worstRank(worst)) {
				worst, worstTools = r, tools
			}
		}
	}
	if best == nil && worst == nil {
		return "", nil
	}
	// The text below is fixed gateway wording; the only inserted values are the task type (fixed menu), counts and
	// allow-listed tool names.
	var b strings.Builder
	ids := []string{}
	b.WriteString("\n\nWHAT HAPPENED BEFORE on this gateway (a guide, not a rule):")
	if best != nil {
		best.Evidence.Used++
		ids = append(ids, best.ID)
		b.WriteString(" " + taskType + " tasks like this one were finished " + strconv.Itoa(best.Evidence.Passed) +
			" times with these tools in this order: " + strings.Join(bestTools, ", ") + ".")
	}
	if worst != nil {
		worst.Evidence.Used++
		ids = append(ids, worst.ID)
		b.WriteString(" Runs that used only " + strings.Join(worstTools, ", ") + " in this order failed " +
			strconv.Itoa(worst.Evidence.Failed) + " times.")
	}
	s.saveLocked()
	return b.String(), ids
}

// worstRank orders antipatterns: the most failures (net of passes) first.
func worstRank(r *expRecord) int { return r.Evidence.Failed - r.Evidence.Passed }

// hintTools returns a record body's tool names when every one is in ok (the run's offered tools), else nil.
// SECURITY: allow-list check (CWE-20); a name the run is not offered, a non-string or an over-long list is refused.
func hintTools(body Map, ok map[string]bool) []string {
	raw, _ := body["tools"].([]any)
	if len(raw) == 0 || len(raw) > expMaxToolSteps {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		n, isStr := v.(string)
		if !isStr || !ok[n] {
			return nil
		}
		out = append(out, n)
	}
	return out
}
