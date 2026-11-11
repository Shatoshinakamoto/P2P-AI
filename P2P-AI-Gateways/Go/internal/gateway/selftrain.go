package gateway

// selftrain.go -- idle evaluation jobs and the score store (docs/features/network-self-training.md section 2.3,
// ADR-023 slice S2c). Level A of idle-time self-training: measurement only, no weights are trained or moved.
//
// What it does: when an attached node says it is idle (`idle_ready` in its heartbeat) and its capabilities list the
// idle-work kind `eval`, the gateway may send one signed `eval_job`: a few short questions with known answers, built
// here from random numbers, for one model the node has loaded. The node answers at temperature 0; the gateway grades
// the answers itself and keeps pass counts per (model digest, environment, node trust level).
//
// Inputs: node heartbeats and capabilities (untrusted, strictly typed), the node's `command_result` (untrusted model
// output). Outputs: `selftrain/scores.json` under the workspace folder and `GET /v1/experimental/self-training`.
// Trust boundary: everything a node reports. The node never grades itself and never sees the expected answers.
//
// Security controls:
//   - off by default (GATEWAY_SELF_TRAINING); a persisted pause switch for admins; nothing is sent unless the node
//     opted in AND reports idle_ready AND is routed (approved, when approval is required) (NIST AC-3, CM-7);
//   - only nodes at GATEWAY_SELF_TRAINING_SCORE_TRUST or above (default trusted) are measured, and the trust level
//     is checked again when the answer arrives: self-reported scores of strangers are not collected by default
//     (CWE-807, T3 of the feature page);
//   - bounded work: one eval per node at a time, two gateway-wide, a pause between evals of one node, one eval per
//     (digest, environment, trust) per GATEWAY_SELF_TRAINING_EVAL_HOURS, a result deadline (CWE-400, CWE-770);
//   - task parameters come from a CSPRNG, so a node cannot return memorised answers (CWE-330);
//   - answers are data: capped, never executed, never stored (only counts are), never logged (CWE-20, CWE-532);
//   - the store holds no node identity, no prompt and no answer text; the file is owner-only, capped, and a damaged
//     file stops start-up instead of silently forgetting the pause switch (CWE-636).
//
// Lock order: nodeAttach.mu and selfTrainStore.mu are never held together.
// Dependencies: standard library only.

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	stVersion        = 1
	stMaxTokens      = 64   // per answer; the node's own limit is 256
	stMaxAnswerBytes = 400  // the node's cap, applied again here
	stMaxInFlight    = 2    // evals outstanding gateway-wide
	stMaxScores      = 2000 // score rows kept; the stalest drop first
)

// stResultTimeout bounds the wait for one eval's result (8 tasks of at most 120 s each on the node, plus heartbeats).
// stPeerGap is the pause before the same node is offered another eval, whatever the last one's outcome.
// stAlivePoll is how often a waiting eval checks that the node's session still exists.
// The store copies them once at start (resultTimeout, peerGap, alivePoll), so a test can shorten its own store's
// values without goroutines of another test reading a changed package variable.
const (
	stResultTimeout = 20 * time.Minute
	stPeerGap       = 5 * time.Minute
	stAlivePoll     = 15 * time.Second
)

// stCat is the pass count of one task category.
type stCat struct {
	Tasks  int `json:"tasks"`
	Passed int `json:"passed"`
}

// stScore is one stored row: how a model digest did in one environment, as reported by nodes of one trust level.
type stScore struct {
	ModelDigest string            `json:"model_digest"`
	Model       string            `json:"model"`       // a node-reported name, cleaned; the digest is the identity
	Environment string            `json:"environment"` // the gateway's own label of the node's platform record
	Trust       string            `json:"trust"`
	Runs        int               `json:"runs"`
	Tasks       int               `json:"tasks"`
	Passed      int               `json:"passed"`
	ByCategory  map[string]*stCat `json:"by_category"`
	LastTasks   int               `json:"last_tasks"`
	LastPassed  int               `json:"last_passed"`
	FirstAt     int64             `json:"first_at"`
	LastAt      int64             `json:"last_at"`
}

type stFile struct {
	Version int        `json:"version"`
	Paused  bool       `json:"paused"`
	Scores  []*stScore `json:"scores"`
}

// stCounters are since-start totals for operators (memory only).
type stCounters struct {
	Sent, Completed, Refused, Aborted, Invalid, Timeouts int
}

// selfTrainStore is the coordinator's state. mu guards everything below it.
type selfTrainStore struct {
	g        *Gateway
	path     string
	now      func() time.Time
	minTrust Trust
	every    time.Duration
	stop     chan struct{}
	wg       sync.WaitGroup
	// Fixed after initSelfTraining (tests set them before any node attaches).
	resultTimeout, peerGap, alivePoll time.Duration

	mu       sync.Mutex
	f        stFile
	byKey    map[string]*stScore
	inflight int
	pending  map[string]bool // score keys with an eval outstanding
	n        stCounters
	closed   bool
}

// stTask is one question with the answer the gateway expects. Only id and prompt leave the gateway.
type stTask struct {
	id, cat, prompt string
	grade           func(answer string) bool
}

func stKey(digest, env, trust string) string { return digest + "\x00" + trust + "\x00" + env }

// initSelfTraining opens the score store when GATEWAY_SELF_TRAINING is on (called by New).
func (g *Gateway) initSelfTraining() error {
	if !g.Cfg.SelfTraining {
		return nil
	}
	dir := filepath.Join(g.Cfg.WorkspaceDir, "selftrain")
	if err := os.MkdirAll(dir, 0o700); err != nil { // SECURITY: owner-only folder (CWE-732)
		return err
	}
	minTrust, known := ParseTrust(g.Cfg.SelfTrainingScoreTrust)
	if !known {
		minTrust = TrustPrivate // SECURITY: a value that skipped Validate maps to the strictest level (fail closed)
	}
	s := &selfTrainStore{g: g, path: filepath.Join(dir, "scores.json"), now: time.Now, minTrust: minTrust,
		every: time.Duration(g.Cfg.SelfTrainingEvalHours) * time.Hour, stop: make(chan struct{}),
		byKey: map[string]*stScore{}, pending: map[string]bool{},
		resultTimeout: stResultTimeout, peerGap: stPeerGap, alivePoll: stAlivePoll}
	if err := s.load(); err != nil {
		return err
	}
	g.selftrain = s
	return nil
}

func (s *selfTrainStore) load() error {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.f = stFile{Version: stVersion}
		return nil
	}
	if err != nil {
		return err
	}
	// SECURITY: a damaged file stops start-up; running on would forget an admin's pause (fail closed, CWE-636).
	if len(b) > 16<<20 || json.Unmarshal(b, &s.f) != nil || s.f.Version != stVersion {
		return errors.New("the self-training score file is damaged")
	}
	kept := s.f.Scores[:0]
	for _, r := range s.f.Scores {
		// Rows are re-validated on load: the file is the gateway's own, but a hand edit must not smuggle odd values.
		if r == nil || !hexDigest64.MatchString(r.ModelDigest) || r.Runs < 0 || r.Tasks < 0 || r.Passed < 0 || r.Passed > r.Tasks ||
			len(kept) >= stMaxScores {
			continue
		}
		if _, ok := ParseTrust(r.Trust); !ok {
			continue
		}
		r.Model, r.Environment = safeModelName(r.Model), cleanText(r.Environment, maxMissionEnvText)
		if r.ByCategory == nil {
			r.ByCategory = map[string]*stCat{}
		}
		kept = append(kept, r)
		s.byKey[stKey(r.ModelDigest, r.Environment, r.Trust)] = r
	}
	s.f.Scores = kept
	return nil
}

var hexDigest64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s *selfTrainStore) saveLocked() {
	b, err := json.Marshal(&s.f)
	if err == nil {
		err = writeFileAtomic(s.path, b) // SECURITY: 0600 temp file, then rename (CWE-377, CWE-732)
	}
	if err != nil {
		log.Printf("self-training: saving the scores failed")
	}
}

// close stops waiting evals and saves. Results that arrive later are dropped by the attach layer.
func (s *selfTrainStore) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.stop)
	s.mu.Unlock()
	s.wg.Wait()
	s.mu.Lock()
	s.saveLocked()
	s.mu.Unlock()
}

// setPaused is the admin's persisted switch: while paused no eval is sent (outstanding ones still finish).
func (s *selfTrainStore) setPaused(p bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.f.Paused = p
	s.saveLocked()
}

// selfTrainEvalKind reads the node's capabilities summary: true only for {"enabled": true, "kinds": [..., "eval"]}.
// SECURITY: strict types; anything else means "did not opt in" (CWE-20, fail closed).
func selfTrainEvalKind(v any) bool {
	m, _ := v.(Map)
	if en, ok := m["enabled"].(bool); !ok || !en {
		return false
	}
	kinds, _ := m["kinds"].([]any)
	for i, k := range kinds {
		if i >= 8 {
			break
		}
		if k == "eval" {
			return true
		}
	}
	return false
}

// offer is called on every heartbeat of a peer (no lock held). It sends at most one eval_job when the node is idle
// and opted in, a loaded model is due for measurement, and the caps leave room. It never blocks on the node.
func (s *selfTrainStore) offer(a *nodeAttach, p *attachedPeer) {
	now := s.now()
	type cand struct{ name, digest string }
	var cands []cand
	a.mu.Lock()
	// SECURITY: only a routed peer of this very session that opted in and reports idle, with nothing of ours running
	// on it. p.node is nil until the node is approved, so an unapproved node gets no work (NIST AC-3).
	if a.peers[p.peerID] != p || p.node == nil || !p.idleReady || !p.evalKind || p.evalOut || now.Before(p.evalNext) ||
		p.active > 0 || p.runs > 0 || len(p.jobs) > 0 {
		a.mu.Unlock()
		return
	}
	trust := p.node.Trust()
	if !trust.Meets(s.minTrust) {
		a.mu.Unlock()
		return
	}
	env := peerEnv(p)
	for name, d := range p.loaded {
		if n := safeModelName(name); n != "" && hexDigest64.MatchString(d) {
			cands = append(cands, cand{n, d})
		}
	}
	a.mu.Unlock()
	if len(cands) == 0 {
		return
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].digest < cands[j].digest }) // stable choice across heartbeats

	// Pick the loaded model measured longest ago (never measured first) whose row is due.
	s.mu.Lock()
	if s.closed || s.f.Paused || s.inflight >= stMaxInFlight {
		s.mu.Unlock()
		return
	}
	pick, pickAt, key := -1, int64(0), ""
	for i, c := range cands {
		k := stKey(c.digest, env, trust.String())
		if s.pending[k] {
			continue
		}
		last := int64(0)
		if r := s.byKey[k]; r != nil {
			last = r.LastAt
		}
		if last != 0 && now.Sub(time.Unix(last, 0)) < s.every {
			continue
		}
		if pick < 0 || last < pickAt {
			pick, pickAt, key = i, last, k
		}
	}
	if pick < 0 {
		s.mu.Unlock()
		return
	}
	s.inflight++
	s.pending[key] = true
	s.mu.Unlock()
	c := cands[pick]

	tasks := stMakeTasks()
	wire := make([]Map, 0, len(tasks))
	for _, t := range tasks {
		wire = append(wire, Map{"id": t.id, "prompt": t.prompt})
	}
	a.mu.Lock()
	var (
		cid string
		ch  chan Map
		ok  bool
	)
	if a.peers[p.peerID] == p && !p.evalOut { // re-checked: the lock was released in between
		cid, ch, ok = a.enqueueLocked(p, "eval_job", Map{"job_id": "ev-" + randHex(8), "model_digest": c.digest,
			"tasks": wire, "max_tokens": stMaxTokens}, true)
		if ok {
			p.evalOut, p.evalNext = true, now.Add(s.peerGap)
		}
	}
	a.mu.Unlock()
	s.mu.Lock()
	if !ok || s.closed {
		s.inflight--
		delete(s.pending, key)
		s.mu.Unlock()
		if ok { // closing: give the slot back; the node's answer, if any, is dropped
			a.mu.Lock()
			delete(p.results, cid)
			p.evalOut = false
			a.mu.Unlock()
		}
		return
	}
	s.n.Sent++
	s.wg.Add(1)
	s.mu.Unlock()
	go s.await(a, p, cid, ch, key, c.digest, c.name, env, trust, tasks)
}

// await waits for one eval's result, grades it and books the score. It always frees the node's and the gateway's slot.
func (s *selfTrainStore) await(a *nodeAttach, p *attachedPeer, cid string, ch chan Map, key, digest, name, env string, trust Trust, tasks []stTask) {
	defer s.wg.Done()
	t := time.NewTimer(s.resultTimeout)
	defer t.Stop()
	alive := time.NewTicker(s.alivePoll)
	defer alive.Stop()
	var res Map
wait:
	for {
		select {
		case res = <-ch:
			break wait
		case <-t.C:
			break wait
		case <-s.stop:
			break wait
		case <-alive.C:
			// A node that went away (timed out, or attached again as a new session) will not answer: free the slot.
			a.mu.Lock()
			gone := a.peers[p.peerID] != p
			a.mu.Unlock()
			if gone {
				break wait
			}
		}
	}
	a.mu.Lock()
	delete(p.results, cid)
	p.evalOut = false
	// SECURITY: the node's trust level is read again; an admin may have lowered it while the eval ran, and a score
	// must not be booked under a level the node no longer holds (TOCTOU, CWE-367).
	sameTrust := p.node != nil && p.node.Trust() == trust
	a.mu.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.inflight--
	delete(s.pending, key)
	if res == nil {
		s.n.Timeouts++
		return
	}
	if okv, _ := res["ok"].(bool); !okv {
		if e, _ := res["error"].(Map); e["code"] == "aborted" {
			s.n.Aborted++ // real work or a lost idle condition preempted it: expected, tried again later
		} else {
			s.n.Refused++
		}
		return
	}
	byCat, passed, valid := stGrade(digest, tasks, res["eval"])
	if !valid || !sameTrust {
		s.n.Invalid++
		return
	}
	s.n.Completed++
	now := s.now().Unix()
	r := s.byKey[key]
	if r == nil {
		r = &stScore{ModelDigest: digest, Environment: env, Trust: trust.String(), ByCategory: map[string]*stCat{}, FirstAt: now}
		s.byKey[key] = r
		s.f.Scores = append(s.f.Scores, r)
	}
	r.Model, r.Runs, r.Tasks, r.Passed, r.LastTasks, r.LastPassed, r.LastAt = name, r.Runs+1, r.Tasks+len(tasks), r.Passed+passed, len(tasks), passed, now
	for cat, c := range byCat {
		if r.ByCategory[cat] == nil {
			r.ByCategory[cat] = &stCat{}
		}
		r.ByCategory[cat].Tasks += c.Tasks
		r.ByCategory[cat].Passed += c.Passed
	}
	s.pruneLocked()
	s.saveLocked()
	// The log line carries the cleaned model name, the gateway's own environment label and counts; no answer text.
	log.Printf("self-training: eval of %s on %q (%s nodes): %d of %d passed", name, env, trust, passed, len(tasks))
}

// pruneLocked keeps at most stMaxScores rows, dropping the ones measured longest ago (CWE-770).
func (s *selfTrainStore) pruneLocked() {
	if len(s.f.Scores) <= stMaxScores {
		return
	}
	sort.SliceStable(s.f.Scores, func(i, j int) bool { return s.f.Scores[i].LastAt > s.f.Scores[j].LastAt })
	for _, r := range s.f.Scores[stMaxScores:] {
		delete(s.byKey, stKey(r.ModelDigest, r.Environment, r.Trust))
	}
	s.f.Scores = s.f.Scores[:stMaxScores]
}

// view is the API answer: settings, counters and the newest rows first (copies, safe to marshal without the lock).
func (s *selfTrainStore) view(limit int) Map {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := append([]*stScore{}, s.f.Scores...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].LastAt > rows[j].LastAt })
	out := []Map{}
	for i, r := range rows {
		if i >= limit {
			break
		}
		cats := Map{}
		for k, c := range r.ByCategory {
			cats[k] = Map{"tasks": c.Tasks, "passed": c.Passed}
		}
		rate := 0.0
		if r.Tasks > 0 {
			rate = float64(r.Passed) / float64(r.Tasks)
		}
		out = append(out, Map{"model_digest": r.ModelDigest, "model": r.Model, "environment": r.Environment, "trust": r.Trust,
			"runs": r.Runs, "tasks": r.Tasks, "passed": r.Passed, "pass_rate": rate, "by_category": cats,
			"last_tasks": r.LastTasks, "last_passed": r.LastPassed, "first_at": r.FirstAt, "last_at": r.LastAt})
	}
	return Map{"object": "self_training", "enabled": true, "paused": s.f.Paused, "score_trust": s.minTrust.String(),
		"eval_hours": int(s.every / time.Hour), "in_flight": s.inflight, "scores": out, "count": len(out), "total": len(rows),
		"counters": Map{"sent": s.n.Sent, "completed": s.n.Completed, "refused": s.n.Refused, "aborted": s.n.Aborted,
			"invalid": s.n.Invalid, "timeouts": s.n.Timeouts}}
}

// ---- tasks and grading ----

// stRand returns a uniform number in [lo, hi] from the CSPRNG.
// SECURITY: task parameters must not be predictable, or a node could answer from a table (CWE-330).
func stRand(lo, hi int) int {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(hi-lo+1)))
	if err != nil {
		panic(err) // CSPRNG failure is unrecoverable
	}
	return lo + int(n.Int64())
}

// stWord builds a pronounceable lower-case word of n letters (consonant, vowel, ...); it ends differently than it
// starts, so it is never a palindrome.
func stWord(n int) string {
	const cons, vow = "bdfgklmnprstvz", "aeiou"
	b := make([]byte, n)
	for i := range b {
		if i%2 == 0 {
			b[i] = cons[stRand(0, len(cons)-1)]
		} else {
			b[i] = vow[stRand(0, len(vow)-1)]
		}
	}
	return string(b)
}

var (
	stNumRe  = regexp.MustCompile(`\d+(?:\.0+)?`)
	stWordRe = regexp.MustCompile(`[a-z]+`)
)

// stIsNumber grades "the last number in the answer equals want" ("12 + 30 = 42." passes, "42 or 43" does not).
func stIsNumber(want int) func(string) bool {
	return func(ans string) bool {
		all := stNumRe.FindAllString(ans, -1)
		if len(all) == 0 {
			return false
		}
		last := all[len(all)-1]
		if i := strings.IndexByte(last, '.'); i >= 0 {
			last = last[:i]
		}
		if len(last) > 12 {
			return false
		}
		got, err := strconv.Atoi(last)
		return err == nil && got == want
	}
}

// stIsWord grades "the last word of the answer equals want", case-insensitive.
func stIsWord(want string) func(string) bool {
	return func(ans string) bool {
		all := stWordRe.FindAllString(strings.ToLower(ans), -1)
		return len(all) > 0 && all[len(all)-1] == want
	}
}

// stIsJSON grades "the answer is a JSON object with exactly n=want and ok=true"; one Markdown code fence is allowed.
// SECURITY: decoding untrusted text into a small map only; the input is already capped at 400 bytes (CWE-502 n/a).
func stIsJSON(want int) func(string) bool {
	return func(ans string) bool {
		ans = strings.TrimSpace(ans)
		if strings.HasPrefix(ans, "```") {
			ans = strings.TrimPrefix(ans, "```")
			ans = strings.TrimPrefix(ans, "json")
			if i := strings.LastIndex(ans, "```"); i >= 0 {
				ans = ans[:i]
			}
		}
		var m map[string]any
		if json.Unmarshal([]byte(strings.TrimSpace(ans)), &m) != nil || len(m) != 2 {
			return false
		}
		n, isNum := m["n"].(float64)
		return isNum && n == float64(want) && m["ok"] == true
	}
}

// stMakeTasks builds one job: eight short questions in four categories (arith, string, json, code), each with a
// freshly drawn parameter and a grader that knows the answer. Ids match the node's pattern ^[a-z0-9_]{1,32}$.
func stMakeTasks() []stTask {
	const only = " Answer with the number only."
	a1, b1 := stRand(100, 499), stRand(100, 499)
	a2, b2 := stRand(12, 99), stRand(3, 9)
	a3, b3 := stRand(500, 999), stRand(100, 499)
	w1, w2 := stWord(6), stWord(8)
	letter := w2[stRand(0, len(w2)-1)]
	jn := stRand(10, 9999)
	lo := stRand(1, 9)
	hi := lo + stRand(3, 8)
	sum := 0
	for i := lo; i < hi; i++ {
		sum += i
	}
	x, y, z := stRand(10, 99), stRand(10, 99), stRand(10, 99)
	rev := []byte(w1)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	const py = "What does this Python expression evaluate to?" + only + "\n\n"
	return []stTask{
		{"arith_1", "arith", fmt.Sprintf("What is %d + %d?%s", a1, b1, only), stIsNumber(a1 + b1)},
		{"arith_2", "arith", fmt.Sprintf("What is %d * %d?%s", a2, b2, only), stIsNumber(a2 * b2)},
		{"arith_3", "arith", fmt.Sprintf("What is %d - %d?%s", a3, b3, only), stIsNumber(a3 - b3)},
		{"string_1", "string", fmt.Sprintf("Write the letters of %q in reverse order. Answer with the reversed word only.", w1), stIsWord(string(rev))},
		{"string_2", "string", fmt.Sprintf("How many times does the letter %q appear in %q?%s", string(letter), w2, only), stIsNumber(strings.Count(w2, string(letter)))},
		{"json_1", "json", fmt.Sprintf("Answer with only a JSON object that has the key \"n\" set to the number %d and the key \"ok\" set to true.", jn), stIsJSON(jn)},
		{"code_1", "code", fmt.Sprintf("%ssum(range(%d, %d))", py, lo, hi), stIsNumber(sum)},
		{"code_2", "code", fmt.Sprintf("%smax([%d, %d, %d]) - min([%d, %d, %d])", py, x, y, z, x, y, z), stIsNumber(max(x, y, z) - min(x, y, z))},
	}
}

// stGrade checks the shape of a node's eval result and grades it. valid is false when the result is not exactly an
// answer to this job: wrong digest, wrong number of outputs, an unknown or repeated id, a non-text answer.
// SECURITY: every field is node-controlled; nothing is trusted beyond its type, and the answer is cut to the cap
// before grading (CWE-20, CWE-400). Answers are graded and dropped, never stored.
func stGrade(digest string, tasks []stTask, v any) (byCat map[string]*stCat, passed int, valid bool) {
	ev, _ := v.(Map)
	outs, _ := ev["outputs"].([]any)
	if ev["model_digest"] != digest || len(outs) != len(tasks) {
		return nil, 0, false
	}
	answers := map[string]string{}
	for _, o := range outs {
		m, _ := o.(Map)
		id, okID := m["id"].(string)
		text, okText := m["text"].(string)
		if _, dup := answers[id]; !okID || !okText || dup {
			return nil, 0, false
		}
		if len(text) > stMaxAnswerBytes {
			text = text[:stMaxAnswerBytes]
		}
		answers[id] = strings.ToValidUTF8(text, "")
	}
	byCat = map[string]*stCat{}
	for _, t := range tasks {
		ans, found := answers[t.id]
		if !found {
			return nil, 0, false
		}
		c := byCat[t.cat]
		if c == nil {
			c = &stCat{}
			byCat[t.cat] = c
		}
		c.Tasks++
		if t.grade(ans) {
			c.Passed++
			passed++
		}
	}
	return byCat, passed, true
}
