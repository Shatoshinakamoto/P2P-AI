package gateway

// orchestration_plan_tools.go -- two small tools of the `orchestration` gateway toolkit (0.3.0): `plan_step` and
// `time_now`. Proposed in docs/features/tool-capability-plan.md (section 2) after the public MCP reference servers
// "Sequential Thinking" and "Time"; written here from scratch so nothing third-party is bundled.
//
// plan_step: a scratchpad that makes a model write its plan as numbered steps, one call per step. Small models
// follow a plan they wrote down better than one they only "thought". The tool keeps no state: the plan lives in
// the run's own messages (the model's call), and the answer only says where the model is and what to do next.
//
// time_now: the current date and time (UTC, and optionally in one IANA time zone). A model has no clock, and
// dates in commit messages, changelogs or file names are otherwise guessed.
//
// Inputs: arguments written by a model (untrusted). Outputs: small JSON answers built by the gateway.
//
// SECURITY controls:
//   - Both tools read nothing from the project, a node or the network and change nothing (access class read; no
//     approval). They cannot be used to reach data the run could not already see (NIST AC-3, AC-6).
//   - plan_step never repeats the model's text in its answer, so it cannot be used to launder instructions into a
//     "tool result" (OWASP LLM01); sizes and counts are bounded (CWE-770, CWE-20).
//   - time_now: the zone name is checked against a strict pattern before it is looked up, because the standard
//     library resolves zone names as file paths under the zone database (CWE-22); the embedded database
//     (time/tzdata) is used when the image has none, so the answer does not depend on host files. Only the
//     gateway's clock is exposed, which every HTTP response already shows in its Date header (no CWE-200 issue).
//   - Off unless GATEWAY_ORCHESTRATION_TOOLS, like the rest of the toolkit (NIST CM-7).
//
// Dependencies: standard library only (time/tzdata embeds the IANA zone database, about 450 KiB).

import (
	"math"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // zone names work in minimal images without /usr/share/zoneinfo
	"unicode/utf8"
)

const (
	planMaxSteps     = 20   // most steps in one plan
	planMaxThought   = 1000 // bytes of one step's text
	timeZoneMaxBytes = 64
)

// timeZoneRe: IANA zone names such as "Europe/Berlin", "America/Argentina/Buenos_Aires", "UTC", "Etc/GMT+2".
// SECURITY: no dots, backslashes or leading slash, so the name cannot leave the zone database (CWE-22).
var timeZoneRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+){0,2}$`)

// timeNowFunc is the clock (replaced in tests).
var timeNowFunc = time.Now

// orchestrationPlanTools are the definitions of plan_step and time_now (registered by orchestration_tools.go).
func orchestrationPlanTools() []workspaceTool {
	return []workspaceTool{
		{Name: "plan_step",
			Desc: "Write down one step of your plan before you act on it. Use it for work that needs more than two tool " +
				"calls: call it with step 1, do that step with the right tool, then call it again for the next step. " +
				"It stores nothing and reads nothing; it only keeps your plan in order.",
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"step", "total", "thought"}, "properties": Map{
				"step":    Map{"type": "integer", "minimum": 1, "maximum": planMaxSteps, "description": "Number of this step, starting at 1."},
				"total":   Map{"type": "integer", "minimum": 1, "maximum": planMaxSteps, "description": "How many steps you expect in all; you may change it later."},
				"thought": Map{"type": "string", "minLength": 1, "maxLength": planMaxThought, "description": "What this step does and which tool it needs, in one or two sentences."},
				"done":    Map{"type": "boolean", "description": "true when this is the last step and the work is finished after it."},
			}}},
		{Name: "time_now",
			Desc: "Get the current date and time: UTC, the weekday and, if you name one, the local time in a time zone. " +
				"Use it whenever you need today's date, for example in a changelog entry or a file name.",
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
				"timezone": Map{"type": "string", "maxLength": timeZoneMaxBytes, "description": "Optional IANA time zone, for example Europe/Berlin or America/New_York."},
			}}},
	}
}

// wholeArg reads a whole number argument in [lo, hi].
func wholeArg(v any, lo, hi float64) (int, bool) {
	f, isNum := v.(float64)
	if !isNum || f != math.Trunc(f) || f < lo || f > hi {
		return 0, false
	}
	return int(f), true
}

// orchestrationPlanStep acknowledges one step of a model's plan and says what to do next.
//
// SECURITY: stateless and side-effect free; the model's thought is validated (size, UTF-8) and never echoed.
func orchestrationPlanStep(_ *Gateway, c *toolCall) (Map, bool, *apiErr) {
	step, okStep := wholeArg(c.args["step"], 1, planMaxSteps)
	total, okTotal := wholeArg(c.args["total"], 1, planMaxSteps)
	if !okStep || !okTotal {
		return poolToolErr("invalid_argument", "step and total must be whole numbers from 1 to 20")
	}
	if step > total {
		return poolToolErr("invalid_argument", "step is larger than total; raise total or finish")
	}
	thought, isStr := c.args["thought"].(string)
	if !isStr || strings.TrimSpace(thought) == "" || len(thought) > planMaxThought || !utf8.ValidString(thought) {
		return poolToolErr("invalid_argument", "thought must be a non-empty text of at most 1000 bytes")
	}
	done := false
	if v, present := c.args["done"]; present {
		b, isBool := v.(bool)
		if !isBool {
			return poolToolErr("invalid_argument", "done must be true or false")
		}
		done = b
	}
	// Fixed, gateway-written guidance: the next action is always a real tool call or the final answer, so a model
	// does not loop on planning alone.
	next := "Now carry out this step with one tool call. Do not call plan_step again before you have done that."
	if done || step == total {
		next = "This is the last step. Carry it out, then give your final answer in plain text."
	}
	return Map{"object": "orchestration.plan_step", "step": step, "total": total, "remaining": total - step, "next": next}, false, nil
}

// orchestrationTimeNow returns the gateway's current time in UTC and, when asked, in one IANA time zone.
//
// SECURITY: the zone name is pattern-checked before time.LoadLocation resolves it (CWE-22, see the file header).
func orchestrationTimeNow(_ *Gateway, c *toolCall) (Map, bool, *apiErr) {
	now := timeNowFunc().UTC()
	out := Map{"object": "orchestration.time", "utc": now.Format(time.RFC3339), "date": now.Format("2006-01-02"),
		"weekday": now.Weekday().String(), "unix": now.Unix()}
	if v, present := c.args["timezone"]; present {
		name, isStr := v.(string)
		if !isStr || len(name) > timeZoneMaxBytes || !timeZoneRe.MatchString(name) {
			return poolToolErr("invalid_argument", "timezone must be an IANA name such as Europe/Berlin")
		}
		loc, err := time.LoadLocation(name)
		if err != nil {
			return poolToolErr("invalid_argument", "unknown time zone; use an IANA name such as Europe/Berlin")
		}
		local := now.In(loc)
		_, offset := local.Zone()
		out["local"] = Map{"timezone": loc.String(), "time": local.Format(time.RFC3339), "date": local.Format("2006-01-02"),
			"weekday": local.Weekday().String(), "utc_offset_minutes": offset / 60}
	}
	return out, false, nil
}
