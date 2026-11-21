package node

// joblog.go - the node's job log lines (NODE-SPEC section 12, request attribution): one line when a run_inference job
// is accepted, with the job id and the gateway's request id (gateway_request_id, the X-Request-Id the client got), and
// one line when any job's terminal event is posted, with the outcome. With these an operator can follow one request
// from the client through the gateway's access log to the node.
//
// Inputs / trust boundaries: the values come from a verified (signed) gateway command, but are still treated as
// untrusted text before they reach the log.
//
// SECURITY controls:
//   - CWE-117 / CWE-113: the request id is kept only when it matches ^[A-Za-z0-9._:-]{1,64}$; the job id and error
//     code are cleaned of control and format characters and cut (activityText), so no value can start a fake line.
//   - CWE-532: never a prompt, answer, file, tool argument, key or token; only ids and outcome codes (NIST AU-3).
//   - Shared vectors spec/vectors.json "job_log" keep all five nodes on the same rule.
//
// Dependencies: Go standard library only.

import (
	"log"
	"regexp"
)

var gatewayRequestIDRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// gatewayRequestID returns the run_inference body's gateway_request_id when it is a string the allow-list accepts,
// else "" (left out of the log).
func gatewayRequestID(v any) string {
	s, ok := v.(string)
	if !ok || !gatewayRequestIDRe.MatchString(s) {
		return ""
	}
	return s
}

// logJobAccepted writes the line for an accepted run_inference job.
func logJobAccepted(jobID string, body map[string]any) {
	rid := gatewayRequestID(body["gateway_request_id"])
	if rid == "" {
		rid = "-"
	}
	log.Printf("job %s accepted (gateway request %s)", activityText(jobID, 64), rid)
}

// logJobEnded writes the line for a job's terminal event: "completed" or the error code.
func logJobEnded(jobID string, ev map[string]any) {
	outcome := "completed"
	if t, _ := ev["type"].(string); t == "error" {
		outcome = "error unknown"
		if e, ok := ev["error"].(map[string]any); ok {
			if c, _ := e["code"].(string); activityText(c, 40) != "" {
				outcome = "error " + activityText(c, 40)
			}
		}
	}
	log.Printf("job %s ended: %s", activityText(jobID, 64), outcome)
}
