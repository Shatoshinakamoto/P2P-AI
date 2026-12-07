// feedback_test.go -- tests of shared ratings (ADR-059 SF2, choice S5): only a key's own finished jobs, closed
// fields, comments only when switched on and redacted, no text or identities in stats, and the reputation feed's
// rules (3 distinct keys, once per key and node per day, public nodes only).
//
// Security: CWE-20, CWE-359, CWE-532, CWE-639, CWE-799; NIST PT-2, SI-10.
package gateway

import (
	"strings"
	"testing"
)

func TestCleanComment(t *testing.T) {
	in := "Wrong answer\x00\x1b[31m mail me at a.b@example.org from 10.1.2.3 or fe80::1:2:3 see https://x.example/p?token=abc key sk-ABCDEFGHIJKL12345 " +
		strings.Repeat("z", 300)
	out := cleanComment(in)
	for _, leak := range []string{"a.b@example.org", "10.1.2.3", "fe80::1:2:3", "token=abc", "sk-ABCDEFGHIJKL12345", "\x00", "\x1b"} {
		if strings.Contains(out, leak) {
			t.Errorf("comment keeps %q: %q", leak, out)
		}
	}
	if len([]rune(out)) > feedbackCommentRunes || !strings.HasPrefix(out, "Wrong answer") {
		t.Fatalf("comment: %q", out)
	}
}

// ratedJob runs one chat completion for key and returns its job id.
func ratedJob(t *testing.T, e *env, key string) string {
	t.Helper()
	r := e.call("POST", "/v1/chat/completions", key, chat("hello", nil))
	id := r.h.Get("X-P2P-Job-Id")
	if r.status != 200 || id == "" {
		t.Fatalf("chat: %d %s", r.status, r.text)
	}
	return id
}

func TestFeedbackRoutes(t *testing.T) {
	off := setup(t, nil)
	if r := off.call("POST", "/v1/feedback", off.userKey(-1), Map{"job": "job-0123456789abcdef", "rating": "up"}); r.status != 404 {
		t.Fatalf("feedback off: %d", r.status)
	}
	e := setup(t, func(c *Config) { c.Feedback = true })
	e.addNode("n1", 24, nil)
	user, other := e.userKey(-1), e.userKey(-1)
	job := ratedJob(t, e, user)
	bad := []Map{
		{"job": job, "rating": "meh"},
		{"job": job, "rating": "down", "reason": "hate"},
		{"job": "../../x", "rating": "up"},
		{"job": job, "rating": "up", "prompt": "copy of the prompt"},
		{"job": job, "rating": "up", "comment": "nice"}, // comments are off
	}
	for i, b := range bad {
		if r := e.call("POST", "/v1/feedback", user, b); r.status != 400 {
			t.Errorf("bad body %d: %d %s", i, r.status, r.text)
		}
	}
	// SECURITY: another key cannot rate this answer, and the answer looks unknown (CWE-639).
	if r := e.call("POST", "/v1/feedback", other, Map{"job": job, "rating": "down"}); r.status != 404 {
		t.Fatalf("other key: %d", r.status)
	}
	if r := e.call("POST", "/v1/feedback", user, Map{"job": "job-0123456789abcdef", "rating": "up"}); r.status != 404 {
		t.Fatalf("unknown job: %d", r.status)
	}
	if r := e.call("POST", "/v1/feedback", user, Map{"job": job, "rating": "down", "reason": "wrong"}); r.status != 200 || r.json["reputation_mark"] != false {
		t.Fatalf("rate: %d %s", r.status, r.text)
	}
	// A second rating of the same job replaces the first.
	e.call("POST", "/v1/feedback", user, Map{"job": job, "rating": "up"})
	st := e.call("GET", "/v1/admin/feedback/stats?days=7", adminKey, nil)
	if st.status != 200 || !strings.Contains(st.text, `"up":1`) || !strings.Contains(st.text, `"down":0`) || strings.Contains(st.text, "key_hash") || strings.Contains(st.text, "n1") {
		t.Fatalf("stats: %d %s", st.status, st.text)
	}
	if r := e.call("GET", "/v1/admin/feedback/stats?days=500", adminKey, nil); r.status != 400 {
		t.Fatalf("days out of range: %d", r.status)
	}
	if r := e.call("GET", "/v1/admin/feedback/stats", user, nil); r.status != 401 && r.status != 403 {
		t.Fatalf("stats by a user key: %d", r.status)
	}
}

func TestFeedbackComments(t *testing.T) {
	e := setup(t, func(c *Config) { c.Feedback, c.FeedbackComments = true, true })
	e.addNode("n1", 24, nil)
	user := e.userKey(-1)
	job := ratedJob(t, e, user)
	r := e.call("POST", "/v1/feedback", user, Map{"job": job, "rating": "down", "reason": "other", "comment": "write me at me@example.org"})
	if r.status != 200 || r.json["comment_saved"] != true {
		t.Fatalf("comment: %d %s", r.status, r.text)
	}
	e.gw.feedback.mu.Lock()
	c := e.gw.feedback.ratings[job].Comment
	e.gw.feedback.mu.Unlock()
	if strings.Contains(c, "me@example.org") || !strings.Contains(c, "[email]") {
		t.Fatalf("stored comment: %q", c)
	}
	if st := e.call("GET", "/v1/admin/feedback/stats", adminKey, nil); strings.Contains(st.text, "write me") || st.json["comments"] != float64(1) {
		t.Fatalf("stats show comment text: %s", st.text)
	}
	if r := e.call("POST", "/v1/feedback", user, Map{"job": job, "rating": "down", "comment": strings.Repeat("x", 281)}); r.status != 400 {
		t.Fatalf("long comment: %d", r.status)
	}
}

func TestFeedbackReputationFeed(t *testing.T) {
	e := setup(t, func(c *Config) { c.Feedback, c.FeedbackReputation, c.Reputation = true, true, true })
	e.addNode("pub1", 24, nil)
	e.gw.Reg.mu.Lock()
	for _, n := range e.gw.Reg.Nodes {
		n.SetTrust(TrustPublic)
	}
	e.gw.Reg.mu.Unlock()
	rateDown := func() Map {
		_, secret, _ := e.gw.Keys.CreateWithTrust("p", "user", nil, nil, "public")
		job := ratedJob(t, e, secret)
		r := e.call("POST", "/v1/feedback", secret, Map{"job": job, "rating": "down", "reason": "wrong"})
		if r.status != 200 {
			t.Fatalf("rate: %d %s", r.status, r.text)
		}
		return r.json
	}
	if rateDown()["reputation_mark"] != false || rateDown()["reputation_mark"] != false {
		t.Fatal("a mark before 3 distinct keys")
	}
	if rateDown()["reputation_mark"] != true {
		t.Fatal("no mark after 3 distinct keys")
	}
	// The node's name is kept with the rating (7 days) but never shown.
	if st := e.call("GET", "/v1/admin/feedback/stats", adminKey, nil); strings.Contains(st.text, "pub1") {
		t.Fatalf("stats name the node: %s", st.text)
	}
	// Trusted nodes never get marks.
	if e.gw.Reg.FeedbackMark("pub1", 100) {
		t.Fatal("weight above the bound accepted")
	}
	e.gw.Reg.mu.Lock()
	for _, n := range e.gw.Reg.Nodes {
		n.SetTrust(TrustTrusted)
	}
	e.gw.Reg.mu.Unlock()
	if e.gw.Reg.FeedbackMark("pub1", 1) {
		t.Fatal("a trusted node got a rating mark")
	}
}
