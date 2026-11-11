package gateway

// experience.go -- the experience store: what worked and what did not, as small records without project text
// (docs/features/network-self-training.md section 2.1, ADR-023 slice S1).
//
// Purpose: the first level of "models learn from each other" needs no training. The gateway watches its own
// Autopilot missions and agent runs and keeps four kinds of record: a `recipe` (the tool sequence of a run that
// finished its task), a `route` (how often a kind of task passed or failed on a model and environment), an
// `antipattern` (the tool sequence of a run that failed) and a `fact` (one sentence a person wrote about an OS,
// language or tool). Records are the data for the planned prompt examples (S1b, with the Autopilot thread), for the
// router (S4) and for sharing between gateways (S3). Nothing here changes a prompt yet.
//
// Inputs: mission and run records the gateway already holds (trusted structure, untrusted text that is NOT copied),
// and admin requests that add or delete a `fact`. Outputs: a JSON state file under the workspace dir and the
// /v1/experimental/experience API (experience_api.go).
//
// Security controls:
//   - a record carries shapes and counts only: tool NAMES in order, a task TYPE from a fixed menu, the environment
//     label the mission already shows, the model name; never a task title, a path, an argument, a prompt or a result
//     (NIST AC-4, CWE-200, CWE-359);
//   - a `fact` is written by an admin, cleaned (cleanText), capped at expMaxFactBytes and refused when it looks like
//     a credential (guardSecretRes); a model cannot write one (OWASP LLM01; CWE-20);
//   - identity is the SHA-256 of the canonical JSON of the record's content, so the same experience merges into one
//     record and a duplicate cannot inflate the store (CWE-770); the store is capped by GATEWAY_EXPERIENCE_MAX_RECORDS
//     and records expire after expMaxLifetimeS;
//   - origin_trust is the lowest node level that may have served the run (the run's required trust), so a consumer
//     can refuse records that came from public work;
//   - the state file is written atomically, owner-only, and a damaged file stops start-up (fail closed, CWE-636);
//   - off by default (GATEWAY_EXPERIENCE); when off the store does not exist and the API answers 503.
// Dependencies: Go standard library only.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	expVersion       = 1
	expMaxLifetimeS  = 90 * 24 * 3600 // a record not seen again for 90 days is dropped
	expMaxFactBytes  = 400
	expMaxToolSteps  = 16   // steps kept in a recipe or antipattern
	expMaxEventLines = 4096 // events read from one run's log when extracting its tool sequence
)

var expKinds = map[string]bool{"recipe": true, "fact": true, "route": true, "antipattern": true}
var expTaskTypes = map[string]bool{"code": true, "test": true, "docs": true, "research": true, "tool_call": true}

// expEvidence counts what happened around a record. Counts only; no text.
type expEvidence struct {
	Seen   int `json:"seen"`   // times this experience was observed
	Passed int `json:"passed"` // task done, or (recipe) the mission's acceptance checks passed afterwards
	Failed int `json:"failed"` // task failed
	Used   int `json:"used"`   // times offered to a model (S1b; 0 until then)
}

// expRecord is one experience record. ID is derived from the content (expIdentity); sig and gateway_id are set only
// when a record is published to other gateways (S3) and stay empty for local records.
type expRecord struct {
	V           int         `json:"v"`
	ID          string      `json:"id"`
	GatewayID   string      `json:"gateway_id,omitempty"`
	IssuedAt    int64       `json:"issued_at"`
	ExpiresAt   int64       `json:"expires_at"`
	Kind        string      `json:"kind"`
	TaskType    string      `json:"task_type"`
	Environment string      `json:"environment,omitempty"`
	Model       string      `json:"model,omitempty"`
	Body        Map         `json:"body"`
	Evidence    expEvidence `json:"evidence"`
	OriginTrust string      `json:"origin_trust"`
	Sig         string      `json:"sig,omitempty"`
}

// identity is the content a record's id is computed from: everything but time, evidence and signature.
func (r *expRecord) identity() Map {
	return Map{"v": r.V, "kind": r.Kind, "task_type": r.TaskType, "environment": r.Environment, "model": r.Model, "body": r.Body}
}

// expIdentity returns the SHA-256 (hex) of the canonical JSON of a record's content (the same canonical form as
// discovery advertisements, so the TypeScript library can compute the same id in S3).
func expIdentity(r *expRecord) (string, error) {
	c, err := canonJSON(r.identity())
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(c))
	return hex.EncodeToString(sum[:]), nil
}

// score orders records when the store is full: evidence first, then age. Higher stays.
func (r *expRecord) score() int {
	return 2*r.Evidence.Passed + r.Evidence.Used + r.Evidence.Seen - 2*r.Evidence.Failed
}

type expFile struct {
	Version int          `json:"version"`
	Records []*expRecord `json:"records"`
}

// experienceStore holds the records of this gateway. It has its own lock and never calls into the mission or run
// stores, so it can be called while those hold theirs.
type experienceStore struct {
	g    *Gateway
	path string
	mu   sync.Mutex
	f    expFile
	byID map[string]*expRecord
	now  func() time.Time
	// Foreign records (experience_share.go, slice S3): what other federation members shared, kept apart from this
	// gateway's own records so they never merge into, outrank or evict them. cursor is the id of the last own
	// record sent to the hub (shareBatch walks the store in rounds). All guarded by mu.
	fpath     string
	ff        expFile
	byForeign map[string]*expRecord // gateway_id + "/" + id
	cursor    string
}

// initExperience opens the store when GATEWAY_EXPERIENCE is on (called by New, after the run and mission stores).
func (g *Gateway) initExperience() error {
	if !g.Cfg.Experience {
		return nil
	}
	dir := filepath.Join(g.Cfg.WorkspaceDir, "experience")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	s := &experienceStore{g: g, path: filepath.Join(dir, "experience.json"), byID: map[string]*expRecord{}, now: time.Now,
		fpath: filepath.Join(dir, "foreign.json"), byForeign: map[string]*expRecord{}}
	if err := s.load(); err != nil {
		return err
	}
	if err := s.loadForeign(); err != nil {
		return err
	}
	g.experience = s
	return nil
}

func (s *experienceStore) load() error {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.f = expFile{Version: expVersion}
		return nil
	}
	if err != nil {
		return err
	}
	// SECURITY: a damaged store stops start-up rather than silently forgetting records or their caps (CWE-636).
	if len(b) > 64<<20 || json.Unmarshal(b, &s.f) != nil || s.f.Version != expVersion {
		return errors.New("the experience file is damaged")
	}
	kept := s.f.Records[:0]
	for _, r := range s.f.Records {
		// Every stored record must still check out: a hand-edited file cannot smuggle in a record of another shape.
		if r == nil || !expKinds[r.Kind] || !expTaskTypes[r.TaskType] || r.Body == nil {
			continue
		}
		if id, err := expIdentity(r); err != nil || id != r.ID || s.byID[id] != nil {
			continue
		}
		s.byID[r.ID] = r
		kept = append(kept, r)
	}
	s.f.Records = kept
	return nil
}

func (s *experienceStore) saveLocked() {
	b, err := json.Marshal(&s.f)
	if err == nil {
		err = writeFileAtomic(s.path, b)
	}
	if err != nil {
		log.Printf("experience: saving failed")
	}
}

func (s *experienceStore) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveLocked()
}

// add merges one observation into the store: an existing record of the same identity gains the evidence, a new one
// is appended. Expired records and, over the cap, the lowest-scoring oldest records are dropped.
func (s *experienceStore) add(r *expRecord, ev expEvidence) (*expRecord, error) {
	r.V = expVersion
	if !expKinds[r.Kind] || !expTaskTypes[r.TaskType] || r.Body == nil {
		return nil, errors.New("invalid record")
	}
	id, err := expIdentity(r)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().Unix()
	cur := s.byID[id]
	if cur == nil {
		r.ID, r.IssuedAt, r.Evidence = id, now, expEvidence{}
		s.byID[id] = r
		s.f.Records = append(s.f.Records, r)
		cur = r
	}
	cur.ExpiresAt = now + expMaxLifetimeS
	cur.Evidence.Seen += ev.Seen
	cur.Evidence.Passed += ev.Passed
	cur.Evidence.Failed += ev.Failed
	cur.Evidence.Used += ev.Used
	// A record seen from lower-trust work keeps the lowest level it ever came from (fail closed for consumers).
	if trustRank(r.OriginTrust) < trustRank(cur.OriginTrust) {
		cur.OriginTrust = r.OriginTrust
	}
	s.pruneLocked(now)
	s.saveLocked()
	return cur, nil
}

// trustRank orders origin levels: public < trusted < private; unknown counts as public.
func trustRank(t string) int {
	switch t {
	case "private":
		return 2
	case "trusted":
		return 1
	}
	return 0
}

func (s *experienceStore) pruneLocked(now int64) {
	kept := s.f.Records[:0]
	for _, r := range s.f.Records {
		if r.ExpiresAt <= now {
			delete(s.byID, r.ID)
			continue
		}
		kept = append(kept, r)
	}
	s.f.Records = kept
	if over := len(s.f.Records) - s.g.Cfg.ExperienceMaxRecords; over > 0 {
		sort.SliceStable(s.f.Records, func(i, j int) bool {
			a, b := s.f.Records[i], s.f.Records[j]
			if a.score() != b.score() {
				return a.score() > b.score()
			}
			return a.ExpiresAt > b.ExpiresAt
		})
		for _, r := range s.f.Records[len(s.f.Records)-over:] {
			delete(s.byID, r.ID)
		}
		s.f.Records = s.f.Records[:len(s.f.Records)-over]
	}
}

// remove deletes one record (admin API).
func (s *experienceStore) remove(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byID[id] == nil {
		return false
	}
	delete(s.byID, id)
	for i, r := range s.f.Records {
		if r.ID == id {
			s.f.Records = append(s.f.Records[:i], s.f.Records[i+1:]...)
			break
		}
	}
	s.saveLocked()
	return true
}

// list returns copies of the records matching the filters (empty = any), highest score first, at most limit.
func (s *experienceStore) list(kind, taskType string, limit int) ([]expRecord, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []expRecord{}
	for _, r := range s.f.Records {
		if (kind == "" || r.Kind == kind) && (taskType == "" || r.TaskType == taskType) {
			out = append(out, *r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score() > out[j].score() })
	total := len(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, total
}

// counts is the overview: records per kind.
func (s *experienceStore) counts() Map {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := map[string]int{}
	for _, r := range s.f.Records {
		c[r.Kind]++
	}
	return Map{"total": len(s.f.Records), "by_kind": c, "max_records": s.g.Cfg.ExperienceMaxRecords, "foreign_total": len(s.ff.Records)}
}

// ---- extraction from missions and runs

// taskTypeOf classifies a task by words of its title and detail into the fixed menu. The text itself is never
// stored; only the type is. Order matters: a task that says "write tests for the parser" is a test task.
func taskTypeOf(title, detail string) string {
	words := strings.Fields(strings.ToLower(cleanText(title+" "+detail, 600)))
	has := func(set ...string) bool {
		for _, w := range words {
			w = strings.Trim(w, ".,;:()[]{}\"'`!?")
			for _, s := range set {
				if w == s {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has("test", "tests", "testing", "pytest", "unittest", "spec", "specs", "assert", "coverage", "fixture", "fixtures"):
		return "test"
	case has("readme", "doc", "docs", "documentation", "document", "changelog", "docstring", "docstrings", "comment", "comments", "tutorial"):
		return "docs"
	case has("research", "investigate", "compare", "survey", "explore", "evaluate", "assess", "review", "analyse", "analyze"):
		return "research"
	}
	return "code"
}

// toolSequence reads a run's event log and returns the names of its completed tool calls in order, consecutive
// repeats collapsed, at most expMaxToolSteps. Names come from the registry (the gateway wrote them), never from the
// model; arguments and results are not read. A missing log gives nil.
func (s *agentStore) toolSequence(runID string) []string {
	if s == nil {
		return nil
	}
	f, err := os.Open(s.eventsPath(runID))
	if err != nil {
		return nil
	}
	defer f.Close()
	return toolSequenceFrom(bufio.NewReaderSize(f, agentMaxEventBytes+64))
}

func toolSequenceFrom(br *bufio.Reader) []string {
	var seq []string
	_, _ = readAgentEvents(br, expMaxEventLines, func(line []byte, _ int, typ string) error {
		if typ != "tool.completed" {
			return nil
		}
		var ev struct {
			Payload struct {
				Tool string `json:"tool"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &ev) != nil || ev.Payload.Tool == "" || !toolNameRe.MatchString(ev.Payload.Tool) {
			return nil
		}
		if len(seq) > 0 && seq[len(seq)-1] == ev.Payload.Tool {
			return nil
		}
		if len(seq) < expMaxToolSteps {
			seq = append(seq, ev.Payload.Tool)
		}
		return nil
	})
	return seq
}

// observeRun records what one Autopilot agent run taught: a route count for its task type, and the tool sequence
// as a recipe (task done) or an antipattern (task failed). Called by the mission store while it holds its own lock;
// this store never calls back. state is the task state the mission assigned ("done" or "failed").
func (s *experienceStore) observeRun(m *mission, run *agentRun, state string) {
	if s == nil || m == nil || run == nil || (state != "done" && state != "failed") {
		return
	}
	title, detail := "", ""
	for _, t := range m.Tasks {
		if t.RunID == run.ID {
			title, detail = t.Title, t.Detail
		}
	}
	tt := taskTypeOf(title, detail)
	ev := expEvidence{Seen: 1}
	if state == "done" {
		ev.Passed = 1
	} else {
		ev.Failed = 1
	}
	base := expRecord{Kind: "route", TaskType: tt, Environment: cleanText(m.Environment, 120), Model: cleanText(run.Model, 120),
		Body: Map{}, OriginTrust: originTrustOf(run.Trust)}
	if _, err := s.add(&base, ev); err != nil {
		log.Printf("experience: route record refused")
	}
	seq := s.g.agents.toolSequence(run.ID)
	if len(seq) == 0 {
		return
	}
	tools := make([]any, len(seq))
	for i, t := range seq {
		tools[i] = t
	}
	rec := base
	rec.Kind = "recipe"
	if state == "failed" {
		rec.Kind = "antipattern"
	}
	rec.Body = Map{"tools": tools}
	if _, err := s.add(&rec, ev); err != nil {
		log.Printf("experience: %s record refused", rec.Kind)
	}
}

// observeMissionPassed is called when a mission's acceptance checks passed: the recipes of its finished tasks earn
// a pass each (the strongest evidence a recipe can have: the checks the owner wrote went green after it).
func (s *experienceStore) observeMissionPassed(m *mission, lookup func(id string) *agentRun) {
	if s == nil || m == nil || lookup == nil {
		return
	}
	for _, t := range m.Tasks {
		if t.State != "done" || t.RunID == "" {
			continue
		}
		run := lookup(t.RunID)
		seq := s.g.agents.toolSequence(t.RunID)
		if run == nil || len(seq) == 0 {
			continue
		}
		tools := make([]any, len(seq))
		for i, x := range seq {
			tools[i] = x
		}
		rec := expRecord{Kind: "recipe", TaskType: taskTypeOf(t.Title, t.Detail), Environment: cleanText(m.Environment, 120),
			Model: cleanText(run.Model, 120), Body: Map{"tools": tools}, OriginTrust: originTrustOf(run.Trust)}
		if _, err := s.add(&rec, expEvidence{Passed: 1}); err != nil {
			log.Printf("experience: recipe record refused")
		}
	}
}

// originTrustOf maps a run's required trust level to the record's origin_trust; unknown counts as public.
func originTrustOf(t string) string {
	switch t {
	case "private", "trusted", "public":
		return t
	}
	return "public"
}

// addFact stores one sentence an admin wrote. SECURITY: cleaned, capped, credential-looking text refused (CWE-20,
// CWE-200); origin_trust is private because a person of this gateway wrote it.
func (s *experienceStore) addFact(taskType, environment, model, text string) (*expRecord, *apiErr) {
	text = cleanText(text, expMaxFactBytes+1)
	if text == "" || len(text) > expMaxFactBytes {
		return nil, newErr(400, "text must be 1 to 400 bytes after cleaning", "invalid_request")
	}
	for _, re := range guardSecretRes {
		if re.MatchString(text) {
			return nil, newErr(400, "text looks like a credential", "invalid_request")
		}
	}
	if taskType == "" {
		taskType = "code"
	}
	if !expTaskTypes[taskType] {
		return nil, newErr(400, "task_type must be code, test, docs, research or tool_call", "invalid_request")
	}
	if len(environment) > 120 || len(model) > 120 || (model != "" && !modelNameRe.MatchString(model)) {
		return nil, newErr(400, "environment or model too long or malformed", "invalid_request")
	}
	rec := &expRecord{Kind: "fact", TaskType: taskType, Environment: cleanText(environment, 120), Model: model, Body: Map{"text": text}, OriginTrust: "private"}
	cur, err := s.add(rec, expEvidence{Seen: 1})
	if err != nil {
		return nil, newErr(500, "could not store the record", "internal")
	}
	return cur, nil
}
