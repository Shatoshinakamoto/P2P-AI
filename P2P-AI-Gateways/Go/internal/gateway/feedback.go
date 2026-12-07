// feedback.go -- shared ratings of answers (ADR-059 phase SF2, choice S5).
//
// Routes:
//
//	POST /v1/feedback                    rate one of this key's own finished answers      (API key, GATEWAY_FEEDBACK)
//	GET  /v1/admin/feedback/stats        totals per model and engine, over ?days=          (admin key)
//
// A rating is {job, rating: "up"|"down", reason?, comment?}. The job must be one this key ran and that finished
// on this gateway in the last 7 days (the gateway's own record, so nobody can rate other people's answers).
// Stored: job id, model, engine, the node's trust level, rating, reason, UTC day, a salted hash of the key (only to
// count distinct people), and with the opt-ins a redacted comment (GATEWAY_FEEDBACK_COMMENTS) or, for 7 days, the
// serving node's name (GATEWAY_FEEDBACK_REPUTATION). Kept 90 days.
//
// Inputs: untrusted JSON from key holders. Outputs: aggregate counts for admins; optional small reputation marks.
//
// Security controls:
//   - Off by default (NIST CM-7); every field from a closed set, unknown fields refused (CWE-20).
//   - Only the key's own finished jobs, one rating per job (a second replaces the first), 120 ratings per key per
//     hour (CWE-639, CWE-799).
//   - Privacy: no prompt, answer or key id; the key is an HMAC-SHA256 under a random per-gateway salt; comments
//     have control characters removed and key, e-mail, IP and URL-query shapes redacted before storing (CWE-359,
//     CWE-532, NIST PT-2). Stats never show comments, node names or key hashes.
//   - Reputation feed (opt-in): only "down" with reason wrong or unsafe, weight 1 (a third of a failed request),
//     only after 3 distinct keys did so within 7 days, at most once per key and node per day, public nodes only,
//     never raises a level and never voids credits (CWE-799, NIST SI-10).
//   - The file is written owner-only and atomically; a damaged file stops start-up (CWE-636).
//
// Dependencies: Go standard library only.
package gateway

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	feedbackJobWindow    = 7 * 24 * time.Hour  // how old a job may be when rated
	feedbackKeep         = 90 * 24 * time.Hour // ratings kept
	feedbackNodeKeep     = 7 * 24 * time.Hour  // node names kept (reputation feed only)
	feedbackMaxJobs      = 200000              // finished jobs remembered for rating
	feedbackMaxRatings   = 200000              // ratings kept
	feedbackPerHour      = 120                 // ratings per key per hour
	feedbackCommentRunes = 280
	feedbackRepKeys      = 3   // distinct keys within feedbackNodeKeep before a mark counts
	feedbackRepWeight    = 1.0 // a third of repFault
	feedbackFileVersion  = 1
	feedbackMaxFileBytes = 128 << 20
)

// feedbackReasons is the closed list of reasons (S5 option A).
var feedbackReasons = map[string]bool{"wrong": true, "unhelpful": true, "unsafe": true, "slow": true, "formatting": true, "other": true}

// Redaction patterns for comments. Linear-time Go regexps on at most 280 runes (CWE-1333 does not apply to RE2).
var (
	fbEmailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	fbIPv4Re  = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	fbIPv6Re  = regexp.MustCompile(`\b(?:[0-9A-Fa-f]{1,4}:){2,7}[0-9A-Fa-f]{0,4}\b`)
	fbQueryRe = regexp.MustCompile(`\?[^\s]*`)
	fbTokenRe = regexp.MustCompile(`\b(?:sk|pk|p2p|ghp|gho|xox[abp]|AKIA)[A-Za-z0-9_\-]{8,}|\b[A-Za-z0-9_\-+/=]{24,}\b`)
)

// feedbackJob is a finished job that may be rated.
type feedbackJob struct {
	Owner, Model, Engine, Trust, Node string
	At                                int64
}

// feedbackRating is one stored rating.
type feedbackRating struct {
	Job     string `json:"job"`
	Model   string `json:"model"`
	Engine  string `json:"engine,omitempty"`
	Trust   string `json:"trust,omitempty"`
	Rating  string `json:"rating"`
	Reason  string `json:"reason,omitempty"`
	Comment string `json:"comment,omitempty"`
	Day     string `json:"day"`
	At      int64  `json:"at"`
	KeyHash string `json:"key_hash"`
	Node    string `json:"node,omitempty"` // reputation feed only; dropped after feedbackNodeKeep
}

type feedbackFile struct {
	Version int               `json:"version"`
	Salt    string            `json:"salt"`
	Ratings []*feedbackRating `json:"ratings"`
	Marks   map[string]int64  `json:"marks,omitempty"` // node|keyhash|day -> at: reputation marks given
}

// feedbackStore holds ratings and the finished jobs that may be rated.
type feedbackStore struct {
	path string
	now  func() time.Time

	mu      sync.Mutex
	salt    []byte
	jobs    map[string]*feedbackJob
	jobList []string
	ratings map[string]*feedbackRating // by job id
	marks   map[string]int64
	hourly  map[string][2]int64 // keyhash -> {hour, count}
}

// initFeedback opens the store (server.go New).
func (g *Gateway) initFeedback() error {
	if !g.Cfg.Feedback {
		return nil
	}
	dir := filepath.Join(g.Cfg.WorkspaceDir, "feedback")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("cannot create the feedback folder")
	}
	s := &feedbackStore{path: filepath.Join(dir, "ratings.json"), now: time.Now, jobs: map[string]*feedbackJob{},
		ratings: map[string]*feedbackRating{}, marks: map[string]int64{}, hourly: map[string][2]int64{}}
	if err := s.load(); err != nil {
		return err
	}
	g.feedback = s
	return nil
}

func (s *feedbackStore) load() error {
	b, err := readCapped(s.path, feedbackMaxFileBytes)
	if errors.Is(err, os.ErrNotExist) {
		s.salt = make([]byte, 32)
		if _, err := rand.Read(s.salt); err != nil { // SECURITY: CSPRNG salt for the key hash
			return err
		}
		return nil
	}
	if err != nil {
		return errors.New("feedback/ratings.json cannot be read")
	}
	var f feedbackFile
	if json.Unmarshal(b, &f) != nil || f.Version != feedbackFileVersion || len(f.Ratings) > feedbackMaxRatings {
		return errors.New("feedback/ratings.json is damaged")
	}
	if s.salt, err = hex.DecodeString(f.Salt); err != nil || len(s.salt) != 32 {
		return errors.New("feedback/ratings.json is damaged")
	}
	for _, r := range f.Ratings {
		if r == nil || !jobIDOnlyRe.MatchString(r.Job) || (r.Rating != "up" && r.Rating != "down") {
			return errors.New("feedback/ratings.json holds a damaged rating")
		}
		s.ratings[r.Job] = r
	}
	if f.Marks != nil {
		s.marks = f.Marks
	}
	return nil
}

func (s *feedbackStore) saveLocked() {
	f := feedbackFile{Version: feedbackFileVersion, Salt: hex.EncodeToString(s.salt), Marks: s.marks}
	ids := make([]string, 0, len(s.ratings))
	for id := range s.ratings {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		f.Ratings = append(f.Ratings, s.ratings[id])
	}
	b, err := json.Marshal(f)
	if err == nil {
		err = writeFileAtomic(s.path, b) // SECURITY: owner-only, atomic (CWE-377)
	}
	if err != nil {
		log.Printf("feedback: saving ratings failed")
	}
}

// jobIDOnlyRe is the shape of a job id the gateway makes ("job-" + 16 hex).
var jobIDOnlyRe = regexp.MustCompile(`^job-[0-9a-f]{16}$`)

// keyHash is the HMAC of a key id under the store's salt: stable per gateway, useless elsewhere (CWE-359).
func (s *feedbackStore) keyHash(keyID string) string {
	m := hmac.New(sha256.New, s.salt)
	m.Write([]byte(keyID))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

// noteJob remembers a finished job so its owner may rate it (setJobState in server.go).
func (s *feedbackStore) noteJob(j *job, node string) {
	if s == nil || j == nil || j.Owner == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, seen := s.jobs[j.ID]; !seen {
		s.jobList = append(s.jobList, j.ID)
	}
	s.jobs[j.ID] = &feedbackJob{Owner: j.Owner, Model: j.Model, Engine: j.ModelEngine, Trust: j.Trust, Node: node, At: s.now().Unix()}
	cut := s.now().Add(-feedbackJobWindow).Unix()
	for len(s.jobList) > 0 {
		old := s.jobs[s.jobList[0]]
		if len(s.jobList) <= feedbackMaxJobs && old != nil && old.At >= cut {
			break
		}
		delete(s.jobs, s.jobList[0])
		s.jobList = s.jobList[1:]
	}
}

// cleanComment removes control characters, caps the length and redacts identifying shapes (CWE-532, CWE-359).
func cleanComment(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= feedbackCommentRunes {
			break
		}
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			r = ' '
		}
		b.WriteRune(r)
		n++
	}
	out := b.String()
	out = fbEmailRe.ReplaceAllString(out, "[email]")
	out = fbQueryRe.ReplaceAllString(out, "?[query]")
	out = fbTokenRe.ReplaceAllString(out, "[key]")
	out = fbIPv4Re.ReplaceAllString(out, "[ip]")
	out = fbIPv6Re.ReplaceAllString(out, "[ip]")
	return strings.TrimSpace(out)
}

// feedbackRoute serves POST /v1/feedback and GET /v1/admin/feedback/stats. handled is false for other paths.
func (g *Gateway) feedbackRoute(w http.ResponseWriter, r *http.Request, ip string) (bool, *apiErr) {
	p := r.URL.Path
	if p != "/v1/feedback" && p != "/v1/admin/feedback/stats" {
		return false, nil
	}
	admin := p == "/v1/admin/feedback/stats"
	k, e := g.auth(ip, r, admin)
	if e != nil {
		return true, e
	}
	if g.feedback == nil {
		return true, newErr(404, "ratings are off on this gateway (GATEWAY_FEEDBACK)", "feedback_off")
	}
	if admin {
		if r.Method != http.MethodGet {
			return true, newErr(405, "method not allowed", "method_not_allowed")
		}
		return true, g.feedbackStats(w, r)
	}
	if r.Method != http.MethodPost {
		return true, newErr(405, "method not allowed", "method_not_allowed")
	}
	body, e := g.readBody(w, r) // the gateway's bounded JSON reader (size cap, one object)
	if e != nil {
		return true, e
	}
	return true, g.feedbackPost(w, k, body)
}

// feedbackPost checks and stores one rating.
func (g *Gateway) feedbackPost(w http.ResponseWriter, k *APIKey, body Map) *apiErr {
	bad := func(msg string) *apiErr { return newErr(400, msg, "invalid_request") }
	for key := range body {
		switch key {
		case "job", "rating", "reason", "comment":
		default:
			return bad("unknown field " + safeField(key))
		}
	}
	jobID, _ := body["job"].(string)
	rating, _ := body["rating"].(string)
	if !jobIDOnlyRe.MatchString(jobID) {
		return bad("job must be a job id")
	}
	if rating != "up" && rating != "down" {
		return bad(`rating must be "up" or "down"`)
	}
	reason := ""
	if v, present := body["reason"]; present {
		reason, _ = v.(string)
		if !feedbackReasons[reason] {
			return bad("reason must be wrong, unhelpful, unsafe, slow, formatting or other")
		}
	}
	comment := ""
	if v, present := body["comment"]; present {
		c, isStr := v.(string)
		if !isStr || utf8.RuneCountInString(c) > feedbackCommentRunes {
			return bad("comment must be text of at most 280 characters")
		}
		if !g.Cfg.FeedbackComments {
			return newErr(400, "comments are off on this gateway (GATEWAY_FEEDBACK_COMMENTS)", "comments_off")
		}
		comment = cleanComment(c)
	}
	s := g.feedback
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	kh := s.keyHash(k.ID)
	// SECURITY: per-key rate limit (CWE-799).
	hour := now.Unix() / 3600
	h := s.hourly[kh]
	if h[0] != hour {
		h = [2]int64{hour, 0}
	}
	if h[1] >= feedbackPerHour {
		e := newErr(429, "too many ratings; try again later", "rate_limited")
		e.retry = float64(3600 - now.Unix()%3600)
		return e
	}
	h[1]++
	s.hourly[kh] = h
	if len(s.hourly) > 100000 {
		for x, v := range s.hourly {
			if v[0] != hour {
				delete(s.hourly, x)
			}
		}
	}
	// SECURITY: only the key's own finished jobs; another key's job looks unknown (CWE-639).
	j := s.jobs[jobID]
	if j == nil || j.Owner != k.ID || now.Unix()-j.At > int64(feedbackJobWindow.Seconds()) {
		return newErr(404, "no finished answer of this key with that job id in the last 7 days", "not_found")
	}
	if _, exists := s.ratings[jobID]; !exists && len(s.ratings) >= feedbackMaxRatings {
		s.pruneLocked(now)
		if len(s.ratings) >= feedbackMaxRatings {
			return newErr(503, "the rating store is full; try again later", "busy")
		}
	}
	rec := &feedbackRating{Job: jobID, Model: j.Model, Engine: j.Engine, Trust: j.Trust, Rating: rating, Reason: reason,
		Comment: comment, Day: now.UTC().Format("2006-01-02"), At: now.Unix(), KeyHash: kh}
	marked := false
	if g.Cfg.FeedbackReputation && j.Trust == TrustPublic.String() && j.Node != "" {
		rec.Node = j.Node // kept 7 days, for the count below only
		if rating == "down" && (reason == "wrong" || reason == "unsafe") {
			marked = s.maybeMarkLocked(g, j.Node, kh, rec.Day, now, rec)
		}
	}
	s.ratings[jobID] = rec
	s.pruneLocked(now)
	s.saveLocked()
	return ok(w, Map{"object": "feedback", "job": jobID, "rating": rating, "reason": reason, "comment_saved": comment != "",
		"reputation_mark": marked})
}

// maybeMarkLocked applies the reputation feed's rules for a qualifying "down" and reports whether a mark was
// given. Caller holds s.mu.
func (s *feedbackStore) maybeMarkLocked(g *Gateway, node, kh, day string, now time.Time, rec *feedbackRating) bool {
	mk := node + "|" + kh + "|" + day
	if _, done := s.marks[mk]; done {
		return false // SECURITY: once per key and node per day (CWE-799)
	}
	cut := now.Add(-feedbackNodeKeep).Unix()
	keys := map[string]bool{kh: true}
	for _, r := range s.ratings {
		if r.Node == node && r.At >= cut && r.Rating == "down" && (r.Reason == "wrong" || r.Reason == "unsafe") {
			keys[r.KeyHash] = true
		}
	}
	if len(keys) < feedbackRepKeys {
		return false // SECURITY: a single person cannot move a node's record
	}
	if g.Reg == nil || !g.Reg.FeedbackMark(node, feedbackRepWeight) {
		return false
	}
	s.marks[mk] = now.Unix()
	log.Printf("feedback: reputation mark on a public node from %d distinct keys", len(keys))
	return true
}

// pruneLocked drops ratings older than feedbackKeep, node names older than feedbackNodeKeep and old marks.
func (s *feedbackStore) pruneLocked(now time.Time) {
	cut, nodeCut := now.Add(-feedbackKeep).Unix(), now.Add(-feedbackNodeKeep).Unix()
	for id, r := range s.ratings {
		switch {
		case r.At < cut:
			delete(s.ratings, id)
		case r.At < nodeCut && r.Node != "":
			r.Node = "" // SECURITY: the node's name is kept 7 days only (S5 option C; CWE-359)
		}
	}
	for k, at := range s.marks {
		if at < nodeCut {
			delete(s.marks, k)
		}
	}
}

// feedbackStats is the admin view: counts per model and engine. Never comments, node names or key hashes.
func (g *Gateway) feedbackStats(w http.ResponseWriter, r *http.Request) *apiErr {
	q := r.URL.Query()
	days := 30
	if v := q.Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 90 {
			return newErr(400, "days must be a whole number from 1 to 90", "invalid_request")
		}
		days = n
	}
	model := q.Get("model")
	if model != "" && !modelNameRe.MatchString(model) {
		return newErr(400, "model must be a model name", "invalid_request")
	}
	s := g.feedback
	now := s.now()
	cut := now.Add(-time.Duration(days) * 24 * time.Hour).Unix()
	type agg struct {
		Model   string         `json:"model"`
		Engine  string         `json:"engine"`
		Up      int            `json:"up"`
		Down    int            `json:"down"`
		Reasons map[string]int `json:"reasons"`
		Keys    int            `json:"distinct_keys"`
		keys    map[string]bool
	}
	s.mu.Lock()
	s.pruneLocked(now)
	by := map[string]*agg{}
	comments := 0
	for _, x := range s.ratings {
		if x.At < cut || (model != "" && x.Model != model) {
			continue
		}
		id := x.Model + "\x00" + x.Engine
		a := by[id]
		if a == nil {
			a = &agg{Model: x.Model, Engine: x.Engine, Reasons: map[string]int{}, keys: map[string]bool{}}
			by[id] = a
		}
		if x.Rating == "up" {
			a.Up++
		} else {
			a.Down++
		}
		if x.Reason != "" {
			a.Reasons[x.Reason]++
		}
		if x.Comment != "" {
			comments++
		}
		a.keys[x.KeyHash] = true
	}
	s.mu.Unlock()
	out := make([]*agg, 0, len(by))
	for _, a := range by {
		a.Keys = len(a.keys)
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Model != out[j].Model {
			return out[i].Model < out[j].Model
		}
		return out[i].Engine < out[j].Engine
	})
	return ok(w, Map{"object": "feedback.stats", "days": days, "data": out, "comments": comments,
		"comments_on": g.Cfg.FeedbackComments, "reputation_feed": g.Cfg.FeedbackReputation})
}

// FeedbackMark adds a small bad mark (weight) to public node name's reputation record, for the opt-in rating feed
// (feedback.go). Unlike Strike it does not count as a failed check and does not void credits. It reports whether
// a public node with that name was found and reputation is on.
//
// SECURITY: public nodes only (repApplies); weight bounded like Strike (CWE-20); never adds good weight.
func (r *Registry) FeedbackMark(name string, weight float64) bool {
	if weight <= 0 || weight > repFault {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock()
	for _, n := range r.Nodes {
		if n.Name == name && r.repApplies(n) {
			r.repEventLocked(n, 0, weight, "rating_down", false, now)
			return true
		}
	}
	return false
}
