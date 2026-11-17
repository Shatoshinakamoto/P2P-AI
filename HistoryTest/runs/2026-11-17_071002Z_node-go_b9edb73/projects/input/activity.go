package node

// activity.go - the node's activity list (gap G1 of docs/restructure/desktop-visibility-and-redesign.md, NODE-SPEC
// section 9.1): the last commands the gateway sent this node and how each ended, for the volunteer's desktop app.
//
// What it keeps: per command, when it arrived, its type, and only metadata: the workspace tool and its path for
// workspace_tool, the model name for load_model, the outcome (ok, refused, failed, forwarded), the error code and how
// long it took. Never a prompt, an answer, file contents, a key, a token or an argument other than the tool's path.
// Read-only, through the loopback status server: GET /activity?limit=N (1 to 500, default 100), newest first.
//
// Inputs / trust boundaries: the commands are signed by the trusted gateway, but tool paths and model names were
// written by a model or a gateway operator, so every string is cut and stripped of control characters (CWE-117) and
// the list is a fixed-size ring (CWE-400). The status server listens on loopback only (CWE-668), as before.
//
// SECURITY controls: metadata only (CWE-200, CWE-532); bounded ring of 500 and at most 256 commands waiting for their
// result (a command whose result never comes, such as one forwarded to a runner, is recorded as "forwarded" when it
// falls out); one mutex, no blocking work under it (CWE-362).
//
// Dependencies: Go standard library only.

import (
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	activityCap   = 500 // entries kept; GET /activity never returns more
	activityWait  = 256 // commands waiting for their result at once
	activityField = 256 // longest kept string (path); shorter caps below
)

// ActivityEntry is one command and how it ended. Every string is cleaned (activityText).
type ActivityEntry struct {
	Time      int64  `json:"time"`                // unix seconds when the command arrived
	Command   string `json:"command"`             // the command type, "unverified" for an envelope that failed its check
	Tool      string `json:"tool,omitempty"`      // workspace_tool: the tool's name
	Path      string `json:"path,omitempty"`      // workspace_tool: the "path" argument, workspace-relative
	Workspace string `json:"workspace,omitempty"` // workspace commands: the workspace id
	Model     string `json:"model,omitempty"`     // load_model: the model name
	Outcome   string `json:"outcome"`             // ok | refused | failed | forwarded
	Code      string `json:"code,omitempty"`      // the error code when not ok
	Ms        int64  `json:"ms"`                  // milliseconds from arrival to result (forwarded: to the hand-off)
}

type activityPending struct {
	e     ActivityEntry
	start time.Time
	seq   uint64
}

// Activity is the ring. The zero value is not usable; call NewActivity.
type Activity struct {
	mu      sync.Mutex
	ring    []ActivityEntry
	next    int
	full    bool
	total   uint64
	seq     uint64
	pending map[string]*activityPending
	now     func() time.Time
}

// NewActivity makes an empty activity list.
func NewActivity() *Activity {
	return &Activity{ring: make([]ActivityEntry, activityCap), pending: map[string]*activityPending{}, now: time.Now}
}

// activityText keeps at most n runes of s without control or format characters (CWE-117, CWE-400).
func activityText(s string, n int) string {
	var b strings.Builder
	k := 0
	for _, r := range s {
		if k >= n {
			break
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		b.WriteRune(r)
		k++
	}
	return b.String()
}

// Begin records that command cid of type typ arrived, with the metadata taken from its body.
func (a *Activity) Begin(cid, typ string, body map[string]any) {
	if a == nil || cid == "" {
		return
	}
	cid = activityText(cid, 128) // SECURITY: bounded key (CWE-400)
	e := ActivityEntry{Command: activityText(typ, 40)}
	if strings.HasPrefix(typ, "workspace_") || strings.HasPrefix(typ, "archive_") {
		e.Workspace = activityText(str(body, "workspace_id"), 80)
	}
	switch typ {
	case "workspace_tool":
		e.Tool = activityText(str(body, "tool"), 64)
		// SECURITY: only the path argument, never contents or other arguments (CWE-200).
		e.Path = activityText(str(sub(body, "arguments"), "path"), activityField)
	case "load_model":
		e.Model = activityText(str(sub(body, "model"), "name"), 120)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	e.Time = now.Unix()
	if len(a.pending) >= activityWait {
		// The oldest waiting command never got a result here (forwarded to a runner, or lost): record it as such.
		var oldK string
		var old *activityPending
		for k, p := range a.pending {
			if old == nil || p.seq < old.seq {
				oldK, old = k, p
			}
		}
		delete(a.pending, oldK)
		old.e.Outcome = "forwarded"
		a.addLocked(old.e)
	}
	a.seq++
	a.pending[cid] = &activityPending{e: e, start: now, seq: a.seq}
}

// End records the result of command cid. Results of commands Begin never saw are ignored.
func (a *Activity) End(cid string, ok bool, code string) {
	if a == nil {
		return
	}
	cid = activityText(cid, 128)
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.pending[cid]
	if p == nil {
		return
	}
	delete(a.pending, cid)
	p.e.Ms = a.now().Sub(p.start).Milliseconds()
	p.e.Outcome, p.e.Code = outcomeOf(ok, code)
	a.addLocked(p.e)
}

// Settle records command cid as "forwarded" if it is still waiting: used after a command was handed to a runner,
// which sends the result itself. A command refused before the hand-off already ended through End.
func (a *Activity) Settle(cid string) {
	if a == nil {
		return
	}
	cid = activityText(cid, 128)
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.pending[cid]
	if p == nil {
		return
	}
	delete(a.pending, cid)
	p.e.Ms = a.now().Sub(p.start).Milliseconds()
	p.e.Outcome = "forwarded"
	a.addLocked(p.e)
}

// Refused records a command that ended before any handler (for example an envelope that failed its signature check).
func (a *Activity) Refused(typ, code string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.addLocked(ActivityEntry{Time: a.now().Unix(), Command: activityText(typ, 40), Outcome: "refused", Code: activityText(code, 40)})
}

// outcomeOf sorts a result into ok, refused (the node said no: policy, limits, bad input) or failed (it tried).
func outcomeOf(ok bool, code string) (string, string) {
	if ok {
		return "ok", ""
	}
	switch code {
	case "internal", "unavailable", "deadline_exceeded":
		return "failed", activityText(code, 40)
	}
	return "refused", activityText(code, 40)
}

func (a *Activity) addLocked(e ActivityEntry) {
	a.ring[a.next] = e
	a.next = (a.next + 1) % len(a.ring)
	if a.next == 0 {
		a.full = true
	}
	a.total++
}

// List returns at most limit entries, newest first, and how many were recorded since the node started.
func (a *Activity) List(limit int) ([]ActivityEntry, uint64) {
	if limit < 1 || limit > activityCap {
		limit = 100
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	n := a.next
	if a.full {
		n = len(a.ring)
	}
	if limit > n {
		limit = n
	}
	out := make([]ActivityEntry, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, a.ring[(a.next-1-i+len(a.ring))%len(a.ring)])
	}
	return out, a.total
}
