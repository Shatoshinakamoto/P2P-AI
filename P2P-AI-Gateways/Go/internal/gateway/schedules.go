// schedules.go -- scheduled prompts (ADR-059 phase SF1, docs/features/chat-schedules-feedback.md).
//
// A key holder saves a prompt with a repeat rule; the gateway runs it at the set times and keeps the answers in
// the schedule's inbox until the chat app collects them. Three kinds (S1):
//   - ask (default): one chat completion, no tools, no files;
//   - plan (opt-in): a read-only agent run on a project; any call that would wait for an approval is refused;
//   - auto (opt-in, GATEWAY_SCHEDULE_AUTO plus the project owner's opt-in): an agent run with file tools whose
//     writes are approved only when the Autopilot guard lets them through.
//
// Inputs: schedules from schedules_api.go (already checked), the gateway clock. Outputs: model calls through the
// normal routing path (completeOnce / agent runs) and inbox entries. Trust boundaries: the stored prompt and the
// answers are the key holder's data; the node that answers is chosen with the schedule's trust floor.
//
// Security controls:
//   - Off by default (GATEWAY_SCHEDULES, NIST CM-7). Refused with GATEWAY_REDIS_URL: the store is per replica.
//   - Storage (S2): one owner-only file per key, written atomically. Prompt, instructions, title and each answer
//     are sealed with AES-256-GCM, a random 96-bit nonce per seal, and additional data = version + key id +
//     schedule id + field, so a sealed value moved to another key, schedule or field does not open (CWE-311,
//     CWE-354, NIST SC-28). Every sealed value must open at start-up (fail closed, CWE-636).
//     GATEWAY_SCHEDULE_PLAIN skips sealing (SECURITY-WARNING, CWE-312; warned at every start).
//   - Every run re-checks the key (revoked = paused), the switch, the model list, the key's limits and the
//     project role (NIST AC-2, AC-3, CWE-613).
//   - Caps (CWE-770): schedules per key and per gateway, text sizes, answer length, inbox 50 answers or 2 MiB,
//     a gateway-wide inbox budget, a daily token cap per key, at most scheduleMaxParallel runs at once, no burst
//     after downtime (one late run), one retry after 5 minutes.
//   - Trust (S4): trusted or private nodes by default; never below the key's own min_trust (NIST AC-4).
//   - Logs carry ids, kinds and fixed reason codes only, never prompt or answer text (CWE-532, NIST AU-9).
//
// Dependencies: Go standard library only.
package gateway

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Kinds, states, trust choices and limits.
const (
	scheduleKindAsk  = "ask"
	scheduleKindPlan = "plan"
	scheduleKindAuto = "auto"

	scheduleActive = "active"
	schedulePaused = "paused"
	scheduleDone   = "done" // a single ("once") schedule that has run

	scheduleTrustTrusted = "trusted" // default: trusted or private nodes
	scheduleTrustOwn     = "own"     // private nodes only
	scheduleTrustKey     = "key"     // the key's own min_trust
	scheduleTrustAny     = "any"     // any node the key may use (the app warns first); never below the key's level

	scheduleMaxTotal       = 1000      // schedules per gateway
	scheduleMaxTextBytes   = 16 << 10  // title + prompt + instructions
	scheduleMaxTitleBytes  = 200       // title alone
	scheduleDefaultTokens  = 1024      // answer length when max_tokens is not given
	scheduleMaxTokens      = 4096      // answer length cap (num_predict)
	scheduleMaxResults     = 50        // inbox answers per schedule
	scheduleMaxInboxBytes  = 2 << 20   // inbox text per schedule
	scheduleMaxAnswerBytes = 64 << 10  // one answer
	scheduleMaxStoreBytes  = 512 << 20 // all inboxes of the gateway together
	scheduleMaxFileBytes   = 96 << 20  // one key's file at start-up
	scheduleKeep           = 30 * 24 * time.Hour
	scheduleRetryAfter     = 5 * time.Minute
	scheduleLateAfter      = 2 * time.Minute  // a run this much after its time is marked late
	scheduleRunNowGap      = 10 * time.Minute // "Run now" at most this often per schedule
	scheduleTick           = 20 * time.Second
	scheduleAskTimeout     = 10 * time.Minute
	scheduleAgentTimeout   = 70 * time.Minute
	scheduleFileVersion    = 1
)

// scheduleMaxParallel bounds the scheduled runs in flight at once (CWE-400). A variable so tests can lower it.
var scheduleMaxParallel = 4

var (
	scheduleIDRe = regexp.MustCompile(`^sch_[0-9a-f]{32}$`)
	resultIDRe   = regexp.MustCompile(`^res_[0-9a-f]{32}$`)
)

// scheduleText is the private part of a schedule: sealed on disk unless GATEWAY_SCHEDULE_PLAIN.
type scheduleText struct {
	Title        string `json:"title,omitempty"`
	Prompt       string `json:"prompt"`
	Instructions string `json:"instructions,omitempty"`
}

// scheduleResult is one inbox entry. Text is sealed (Sealed) or plain (Plain); Size is its length in bytes.
type scheduleResult struct {
	ID     string `json:"id"`
	At     int64  `json:"at"`
	Status string `json:"status"`           // ok | late | failed | skipped
	Reason string `json:"reason,omitempty"` // fixed code (failed, skipped) or the guard's fixed reason (held)
	Held   string `json:"held,omitempty"`   // auto runs: why a write was left for a person
	RunID  string `json:"run_id,omitempty"` // plan and auto: the agent run
	JobID  string `json:"job_id,omitempty"` // ask: the job (for ratings, feedback.go)
	Writes int    `json:"writes,omitempty"`
	Tokens int    `json:"tokens,omitempty"`
	Model  string `json:"model,omitempty"`
	Size   int    `json:"size"`
	Sealed string `json:"sealed,omitempty"`
	Plain  string `json:"plain,omitempty"`
}

// schedule is one stored schedule. Clear-text fields are what the scheduler needs; text is sealed.
type schedule struct {
	ID          string            `json:"id"`
	KeyID       string            `json:"key_id"`
	Kind        string            `json:"kind"`
	ProjectID   string            `json:"project_id,omitempty"`
	Model       string            `json:"model"`
	Trust       string            `json:"trust"`
	Repeat      *scheduleRepeat   `json:"repeat"`
	Temperature *float64          `json:"temperature,omitempty"`
	MaxTokens   int               `json:"max_tokens,omitempty"`
	State       string            `json:"state"`
	PausedWhy   string            `json:"paused_reason,omitempty"`
	NextRun     int64             `json:"next_run,omitempty"`
	LastRun     int64             `json:"last_run,omitempty"`
	LastManual  int64             `json:"last_manual,omitempty"`
	Runs        int               `json:"runs"`
	Retrying    bool              `json:"retrying,omitempty"`
	CreatedAt   int64             `json:"created_at"`
	UpdatedAt   int64             `json:"updated_at"`
	Sealed      string            `json:"sealed,omitempty"`
	Plain       *scheduleText     `json:"plain,omitempty"`
	Results     []*scheduleResult `json:"results,omitempty"`

	inflight bool
}

// scheduleKeyData is one key's file.
type scheduleKeyData struct {
	Version   int         `json:"version"`
	KeyID     string      `json:"key_id"`
	Schedules []*schedule `json:"schedules"`
	Day       string      `json:"day,omitempty"` // UTC day of DayTokens
	DayTokens int64       `json:"day_tokens,omitempty"`
}

// scheduleAutoOptIn records a project owner's opt-in to scheduled Auto runs.
type scheduleAutoOptIn struct {
	By string `json:"by"`
	At int64  `json:"at"`
}

// scheduleGatewayFile holds the gateway-wide state: the admin kill switch and the Auto opt-ins.
type scheduleGatewayFile struct {
	Version   int                          `json:"version"`
	PausedAll bool                         `json:"paused_all,omitempty"`
	Auto      map[string]scheduleAutoOptIn `json:"auto,omitempty"`
}

// scheduleOutcome is what one run produced.
type scheduleOutcome struct {
	text, jobID, runID, held string
	tokens, writes           int
	failed                   string // fixed code; "" = success
}

// scheduleStore holds every schedule in memory and on disk.
type scheduleStore struct {
	g    *Gateway
	dir  string
	aead cipher.AEAD // nil = plain storage (GATEWAY_SCHEDULE_PLAIN)

	mu         sync.Mutex
	keys       map[string]*scheduleKeyData
	byID       map[string]*schedule
	gw         scheduleGatewayFile
	running    int
	inboxBytes int
	closed     bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	now    func() time.Time
	// run executes one schedule's work; tests replace it. Production: (*scheduleStore).execute.
	run func(ctx context.Context, sc *schedule, key *APIKey, text *scheduleText) scheduleOutcome
}

// validScheduleConfig checks the GATEWAY_SCHEDULE* and GATEWAY_FEEDBACK* settings (Config.Validate).
func validScheduleConfig(c *Config) error {
	switch c.Schedules {
	case "", "off":
		c.Schedules = "off"
	case "on":
		c.Schedules = "all"
	case "admin", "all":
	default:
		return errors.New(`GATEWAY_SCHEDULES must be "off", "admin", "on" or "all"`)
	}
	if c.ScheduleMaxPerKey < 1 || c.ScheduleMaxPerKey > 200 {
		return errors.New("GATEWAY_SCHEDULE_MAX_PER_KEY must be 1 to 200")
	}
	if c.ScheduleTokensPerDay < 1000 || c.ScheduleTokensPerDay > 1e9 {
		return errors.New("GATEWAY_SCHEDULE_TOKENS_PER_DAY must be 1000 to 1000000000")
	}
	if c.Schedules != "off" {
		// SECURITY: fail closed: without a key file prompts would be stored in the clear unless the operator
		// chose that explicitly (S2; CWE-311).
		if c.ScheduleKeyFile == "" && !c.SchedulePlain {
			return errors.New("GATEWAY_SCHEDULES needs GATEWAY_SCHEDULE_KEY_FILE (or GATEWAY_SCHEDULE_PLAIN=on)")
		}
		if c.RedisURL != "" {
			return errors.New("GATEWAY_SCHEDULES cannot be used with GATEWAY_REDIS_URL yet (schedules are kept per replica)")
		}
	}
	if c.ScheduleAuto && c.Schedules == "off" {
		return errors.New("GATEWAY_SCHEDULE_AUTO needs GATEWAY_SCHEDULES")
	}
	if (c.FeedbackComments || c.FeedbackReputation) && !c.Feedback {
		return errors.New("GATEWAY_FEEDBACK_COMMENTS and GATEWAY_FEEDBACK_REPUTATION need GATEWAY_FEEDBACK")
	}
	if c.FeedbackReputation && !c.Reputation {
		return errors.New("GATEWAY_FEEDBACK_REPUTATION needs GATEWAY_REPUTATION")
	}
	if c.Feedback && c.RedisURL != "" {
		return errors.New("GATEWAY_FEEDBACK cannot be used with GATEWAY_REDIS_URL yet (ratings are kept per replica)")
	}
	return nil
}

// schedulesAllowed reports whether key k may use schedules (GATEWAY_SCHEDULES).
func (g *Gateway) schedulesAllowed(k *APIKey) bool {
	if g.scheds == nil || k == nil {
		return false
	}
	switch g.Cfg.Schedules {
	case "all":
		return true
	case "admin":
		return k.Role == "admin"
	}
	return false
}

// initSchedules opens the store and starts the clock (server.go New). Errors stop start-up.
func (g *Gateway) initSchedules() error {
	if g.Cfg.Schedules == "" || g.Cfg.Schedules == "off" {
		return nil
	}
	var aead cipher.AEAD
	if g.Cfg.SchedulePlain {
		// SECURITY-WARNING: S2 option B, the operator's explicit choice (CWE-312).
		log.Printf("schedules: WARNING: GATEWAY_SCHEDULE_PLAIN is on: scheduled prompts and answers are stored unsealed and readable on disk and in backups")
	} else {
		key, err := loadConnectorKey(g.Cfg.ScheduleKeyFile) // same file format as the connector key (32 raw bytes or 64 hex)
		if err != nil {
			return fmt.Errorf("GATEWAY_SCHEDULE_KEY_FILE: %w", err)
		}
		blk, err := aes.NewCipher(key)
		if err != nil {
			return err
		}
		if aead, err = cipher.NewGCM(blk); err != nil {
			return err
		}
	}
	s, err := newScheduleStore(g, filepath.Join(g.Cfg.WorkspaceDir, "schedules"), aead)
	if err != nil {
		return err
	}
	g.scheds = s
	s.wg.Add(1)
	go s.clock()
	return nil
}

// newScheduleStore opens dir (created owner-only) and loads every key file.
func newScheduleStore(g *Gateway, dir string, aead cipher.AEAD) (*scheduleStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, errors.New("cannot create the schedules folder")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &scheduleStore{g: g, dir: dir, aead: aead, keys: map[string]*scheduleKeyData{}, byID: map[string]*schedule{},
		gw: scheduleGatewayFile{Version: scheduleFileVersion, Auto: map[string]scheduleAutoOptIn{}}, ctx: ctx, cancel: cancel, now: time.Now}
	s.run = s.execute
	if err := s.load(); err != nil {
		cancel()
		return nil, err
	}
	return s, nil
}

// ---- sealing

func scheduleAAD(keyID, schedID, field string) []byte {
	return []byte("p2p-schedule-v1\x00" + keyID + "\x00" + schedID + "\x00" + field)
}

// seal returns base64(nonce || ciphertext) of plain, bound to key, schedule and field.
func (s *scheduleStore) seal(keyID, schedID, field string, plain []byte) (string, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil { // SECURITY: CSPRNG nonce per seal (NIST SP 800-38D)
		return "", err
	}
	return base64.StdEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, scheduleAAD(keyID, schedID, field))), nil
}

// unseal opens a value made by seal with the same key, schedule and field.
func (s *scheduleStore) unseal(keyID, schedID, field, sealed string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(sealed)
	n := s.aead.NonceSize()
	if err != nil || len(b) < n+s.aead.Overhead() {
		return nil, errors.New("a sealed value is not valid")
	}
	plain, err := s.aead.Open(nil, b[:n], b[n:], scheduleAAD(keyID, schedID, field))
	if err != nil {
		return nil, errors.New("a sealed value does not open with GATEWAY_SCHEDULE_KEY_FILE")
	}
	return plain, nil
}

// setText stores t on sc, sealed or plain.
func (s *scheduleStore) setText(sc *schedule, t *scheduleText) error {
	if s.aead == nil {
		c := *t
		sc.Plain, sc.Sealed = &c, ""
		return nil
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	v, err := s.seal(sc.KeyID, sc.ID, "text", b)
	if err != nil {
		return err
	}
	sc.Sealed, sc.Plain = v, nil
	return nil
}

// text opens sc's private part.
func (s *scheduleStore) text(sc *schedule) (*scheduleText, error) {
	if s.aead == nil {
		if sc.Plain == nil {
			return nil, errors.New("a schedule has no text")
		}
		c := *sc.Plain
		return &c, nil
	}
	if sc.Sealed == "" {
		return nil, errors.New("a schedule has no sealed text (stored plain, but GATEWAY_SCHEDULE_PLAIN is off)")
	}
	b, err := s.unseal(sc.KeyID, sc.ID, "text", sc.Sealed)
	if err != nil {
		return nil, err
	}
	var t scheduleText
	if json.Unmarshal(b, &t) != nil {
		return nil, errors.New("a schedule's text is not valid")
	}
	return &t, nil
}

// resultText opens one inbox entry's text.
func (s *scheduleStore) resultText(sc *schedule, r *scheduleResult) (string, error) {
	if s.aead == nil {
		return r.Plain, nil
	}
	if r.Sealed == "" {
		if r.Size == 0 {
			return "", nil
		}
		return "", errors.New("an answer has no sealed text")
	}
	b, err := s.unseal(sc.KeyID, sc.ID, "result:"+r.ID, r.Sealed)
	return string(b), err
}

// ---- persistence

// keyFile is the file name of keyID's schedules: a hash, so key ids never become path parts (CWE-22).
func (s *scheduleStore) keyFile(keyID string) string {
	h := sha256.Sum256([]byte("p2p-schedule-file\x00" + keyID))
	return filepath.Join(s.dir, "k-"+hex.EncodeToString(h[:16])+".json")
}

func (s *scheduleStore) gatewayFile() string { return filepath.Join(s.dir, "gateway.json") }

// saveKeyLocked writes keyID's file (or removes it when nothing is left). Caller holds s.mu.
func (s *scheduleStore) saveKeyLocked(keyID string) {
	d := s.keys[keyID]
	path := s.keyFile(keyID)
	if d == nil || (len(d.Schedules) == 0 && d.DayTokens == 0) {
		delete(s.keys, keyID)
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("schedules: could not remove an empty schedule file")
		}
		return
	}
	b, err := json.Marshal(d)
	if err == nil {
		err = writeFileAtomic(path, b) // SECURITY: owner-only temporary file, fsync, rename (CWE-377)
	}
	if err != nil {
		log.Printf("schedules: saving key %s failed", keyID)
	}
}

// saveGatewayLocked writes the kill switch and the Auto opt-ins. Caller holds s.mu.
func (s *scheduleStore) saveGatewayLocked() error {
	b, err := json.Marshal(s.gw)
	if err != nil {
		return err
	}
	return writeFileAtomic(s.gatewayFile(), b)
}

// load reads every file once at start-up. SECURITY: a damaged file, a sealed value that does not open, or ids
// that do not match their pattern stop start-up (fail closed, CWE-636).
func (s *scheduleStore) load() error {
	if b, err := readCapped(s.gatewayFile(), 4<<20); err == nil {
		if json.Unmarshal(b, &s.gw) != nil || s.gw.Version != scheduleFileVersion {
			return errors.New("schedules/gateway.json is damaged")
		}
		if s.gw.Auto == nil {
			s.gw.Auto = map[string]scheduleAutoOptIn{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("schedules/gateway.json cannot be read")
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return errors.New("the schedules folder cannot be read")
	}
	total := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "k-") || !strings.HasSuffix(name, ".json") || e.IsDir() {
			continue
		}
		b, err := readCapped(filepath.Join(s.dir, name), scheduleMaxFileBytes)
		if err != nil {
			return errors.New("a schedule file cannot be read or is too large")
		}
		var d scheduleKeyData
		if json.Unmarshal(b, &d) != nil || d.Version != scheduleFileVersion || d.KeyID == "" || s.keyFile(d.KeyID) != filepath.Join(s.dir, name) {
			return errors.New("a schedule file is damaged")
		}
		for _, sc := range d.Schedules {
			if sc == nil || !scheduleIDRe.MatchString(sc.ID) || sc.KeyID != d.KeyID || sc.Repeat == nil || s.byID[sc.ID] != nil {
				return errors.New("a schedule file holds a damaged schedule")
			}
			if _, err := s.text(sc); err != nil {
				return err
			}
			for _, r := range sc.Results {
				if r == nil || !resultIDRe.MatchString(r.ID) {
					return errors.New("a schedule file holds a damaged answer")
				}
				if _, err := s.resultText(sc, r); err != nil {
					return err
				}
				total += r.Size
			}
			s.byID[sc.ID] = sc
		}
		dd := d
		s.keys[d.KeyID] = &dd
	}
	if len(s.byID) > scheduleMaxTotal*2 {
		return errors.New("the schedules folder holds more schedules than any gateway allows")
	}
	s.inboxBytes = total
	return nil
}

// ---- the clock

// clock starts due runs every scheduleTick and drops old answers, until close.
func (s *scheduleStore) clock() {
	defer s.wg.Done()
	t := time.NewTicker(scheduleTick)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
			s.due()
			s.sweep()
		}
	}
}

// close stops the clock and waits for runs in flight (they are cancelled).
func (s *scheduleStore) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.wg.Wait()
}

// due starts every schedule whose time has come, up to scheduleMaxParallel at once.
func (s *scheduleStore) due() {
	now := s.now().Unix()
	s.mu.Lock()
	var start []*schedule
	if !s.closed && !s.gw.PausedAll {
		ids := make([]string, 0, len(s.byID))
		for id := range s.byID {
			ids = append(ids, id)
		}
		sort.Strings(ids) // stable order for tests; fairness comes from NextRun
		sort.SliceStable(ids, func(i, j int) bool { return s.byID[ids[i]].NextRun < s.byID[ids[j]].NextRun })
		for _, id := range ids {
			sc := s.byID[id]
			if s.running >= scheduleMaxParallel {
				break
			}
			if sc.State == scheduleActive && !sc.inflight && sc.NextRun > 0 && sc.NextRun <= now {
				sc.inflight = true
				s.running++
				start = append(start, sc)
			}
		}
	}
	s.mu.Unlock()
	for _, sc := range start {
		s.wg.Add(1)
		go func(sc *schedule) {
			defer s.wg.Done()
			s.runOne(sc, false)
		}(sc)
	}
}

// sweep drops answers older than scheduleKeep.
func (s *scheduleStore) sweep() {
	cut := s.now().Add(-scheduleKeep).Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	for keyID, d := range s.keys {
		changed := false
		for _, sc := range d.Schedules {
			kept := sc.Results[:0]
			for _, r := range sc.Results {
				if r.At < cut {
					s.inboxBytes -= r.Size
					changed = true
					continue
				}
				kept = append(kept, r)
			}
			sc.Results = kept
		}
		if changed {
			s.saveKeyLocked(keyID)
		}
	}
}

// pauseLocked pauses sc with a fixed reason. Caller holds s.mu.
func (s *scheduleStore) pauseLocked(sc *schedule, why string) {
	sc.State, sc.PausedWhy, sc.Retrying = schedulePaused, why, false
	sc.UpdatedAt = s.now().Unix()
	log.Printf("schedules: %s paused (%s)", sc.ID, why)
}

// runOne runs sc once. manual is "Run now": it does not move the regular next run. It always clears inflight.
func (s *scheduleStore) runOne(sc *schedule, manual bool) {
	g := s.g
	started := s.now()
	defer func() {
		if p := recover(); p != nil {
			// SECURITY: a bug in one schedule must not stop the gateway (CWE-755).
			log.Printf("schedules: %s stopped by an internal error", sc.ID)
			s.mu.Lock()
			s.pauseLocked(sc, "internal_error")
			s.mu.Unlock()
		}
		s.mu.Lock()
		sc.inflight = false
		s.running--
		s.saveKeyLocked(sc.KeyID)
		s.mu.Unlock()
	}()
	// ---- re-authorise every run (NIST AC-2, AC-3; CWE-613)
	key := g.Keys.lookup(sc.KeyID)
	s.mu.Lock()
	switch {
	case !manual && sc.State != scheduleActive:
		s.mu.Unlock()
		return
	case key == nil:
		s.pauseLocked(sc, "key_revoked")
	case !g.schedulesAllowed(key):
		s.pauseLocked(sc, "schedules_not_allowed")
	case !key.MayUse(sc.Model):
		s.pauseLocked(sc, "model_not_allowed")
	}
	if sc.State == schedulePaused && !manual {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	if key == nil || !g.schedulesAllowed(key) || !key.MayUse(sc.Model) {
		return
	}
	if why := g.scheduleAccess(sc, key); why != "" {
		s.mu.Lock()
		s.pauseLocked(sc, why)
		s.mu.Unlock()
		return
	}
	if e := g.enforce(key); e != nil {
		s.mu.Lock()
		switch e.code {
		case "quota_exceeded", "usage_unavailable":
			s.pauseLocked(sc, e.code)
		default: // a rate limit: try again in a minute, no answer recorded
			if !manual {
				sc.NextRun = started.Unix() + 60
			}
		}
		s.mu.Unlock()
		return
	}
	// ---- caps (CWE-770)
	s.mu.Lock()
	day := started.UTC().Format("2006-01-02")
	d := s.keys[sc.KeyID]
	if d == nil || s.byID[sc.ID] != sc { // deleted meanwhile
		s.mu.Unlock()
		return
	}
	if d.Day != day {
		d.Day, d.DayTokens = day, 0
	}
	late := !manual && !sc.Retrying && started.Unix()-sc.NextRun > int64(scheduleLateAfter.Seconds())
	skip := ""
	switch {
	case d.DayTokens >= g.Cfg.ScheduleTokensPerDay:
		skip = "daily_tokens"
	case s.inboxBytes >= scheduleMaxStoreBytes:
		skip = "gateway_inbox_full"
	}
	if skip != "" {
		s.addResultLocked(sc, &scheduleResult{Status: "skipped", Reason: skip, Model: sc.Model}, "")
		s.advanceLocked(sc, started, manual)
		s.mu.Unlock()
		return
	}
	text, err := s.text(sc)
	s.mu.Unlock()
	if err != nil {
		s.mu.Lock()
		s.pauseLocked(sc, "text_unreadable")
		s.mu.Unlock()
		return
	}

	out := s.run(s.ctx, sc, key, text)

	s.mu.Lock()
	defer s.mu.Unlock()
	d = s.keys[sc.KeyID]
	if d != nil {
		d.DayTokens += int64(out.tokens)
	}
	if s.byID[sc.ID] != sc { // deleted while it ran
		return
	}
	if s.ctx.Err() != nil {
		// The gateway is stopping: nothing is recorded and NextRun stays, so the run happens (late) after a restart.
		return
	}
	sc.LastRun = started.Unix()
	if out.failed != "" && !manual && !sc.Retrying {
		// One retry after 5 minutes; the failure is recorded only if the retry fails too.
		sc.Retrying = true
		sc.NextRun = started.Add(scheduleRetryAfter).Unix()
		log.Printf("schedules: %s failed (%s); one retry in 5 minutes", sc.ID, out.failed)
		return
	}
	res := &scheduleResult{Status: "ok", Model: sc.Model, JobID: out.jobID, RunID: out.runID, Writes: out.writes,
		Held: out.held, Tokens: out.tokens}
	switch {
	case out.failed != "":
		res.Status, res.Reason = "failed", out.failed
	case late:
		res.Status = "late"
	}
	sc.Runs++
	s.addResultLocked(sc, res, out.text)
	s.advanceLocked(sc, started, manual)
	log.Printf("schedules: %s ran (%s, %s, %d tokens)", sc.ID, sc.Kind, res.Status, out.tokens)
}

// advanceLocked sets the next regular run after a run that started at started. Missed times are not caught up:
// the next run is the first one after now (no burst after downtime). Caller holds s.mu.
func (s *scheduleStore) advanceLocked(sc *schedule, started time.Time, manual bool) {
	sc.Retrying = false
	if manual {
		sc.LastManual = started.Unix()
		return
	}
	after := s.now()
	if after.Before(started) {
		after = started
	}
	if t, ok := sc.Repeat.next(after); ok {
		sc.NextRun = t.Unix()
		return
	}
	sc.NextRun = 0
	if sc.State == scheduleActive {
		sc.State = scheduleDone
	}
}

// addResultLocked adds an inbox entry with text, sealing it, and drops the oldest entries over the caps.
// Caller holds s.mu.
func (s *scheduleStore) addResultLocked(sc *schedule, r *scheduleResult, text string) {
	text, _ = capUTF8(text, scheduleMaxAnswerBytes)
	r.ID = "res_" + randHex(16)
	r.At = s.now().Unix()
	r.Size = len(text)
	if text != "" {
		if s.aead == nil {
			r.Plain = text
		} else if v, err := s.seal(sc.KeyID, sc.ID, "result:"+r.ID, []byte(text)); err == nil {
			r.Sealed = v
		} else {
			r.Size, r.Status, r.Reason = 0, "failed", "seal_failed"
		}
	}
	sc.Results = append(sc.Results, r)
	s.inboxBytes += r.Size
	size := 0
	for _, x := range sc.Results {
		size += x.Size
	}
	for len(sc.Results) > scheduleMaxResults || (size > scheduleMaxInboxBytes && len(sc.Results) > 1) {
		size -= sc.Results[0].Size
		s.inboxBytes -= sc.Results[0].Size
		sc.Results = sc.Results[1:]
	}
}

// scheduleNeed is the trust level a schedule's model calls need (S4). SECURITY: never below the key's own
// min_trust (NIST AC-4); an unknown stored value counts as private (fail closed).
func (g *Gateway) scheduleNeed(sc *schedule, key *APIKey) Trust {
	keyLevel := g.Keys.TrustOf(key)
	switch sc.Trust {
	case scheduleTrustTrusted:
		return stricterTrust(keyLevel, TrustTrusted)
	case scheduleTrustKey, scheduleTrustAny:
		return keyLevel
	}
	return TrustPrivate
}

// scheduleAccess re-checks what a plan or auto schedule needs on every run; it returns a fixed reason or "".
func (g *Gateway) scheduleAccess(sc *schedule, key *APIKey) string {
	if sc.Kind == scheduleKindAsk {
		return ""
	}
	if g.agents == nil || g.projects == nil {
		return "agent_runs_off"
	}
	_, role, err := g.projects.Get(key.ID, sc.ProjectID)
	if err != nil {
		return "project_access"
	}
	if sc.Kind == scheduleKindAuto {
		if !g.Cfg.ScheduleAuto {
			return "auto_not_allowed"
		}
		if !roleAtLeast(role, roleEditor) {
			return "project_access"
		}
		if !g.scheds.autoOptedIn(sc.ProjectID) {
			return "auto_not_opted_in"
		}
	}
	return ""
}

// autoOptedIn reports whether the project's owner allowed scheduled Auto runs.
func (s *scheduleStore) autoOptedIn(projectID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, on := s.gw.Auto[projectID]
	return on
}

// execute is the production run of one schedule.
func (s *scheduleStore) execute(ctx context.Context, sc *schedule, key *APIKey, t *scheduleText) scheduleOutcome {
	g := s.g
	need := g.scheduleNeed(sc, key)
	var msgs []Map
	if t.Instructions != "" {
		msgs = append(msgs, Map{"role": "system", "content": t.Instructions})
	}
	msgs = append(msgs, Map{"role": "user", "content": t.Prompt})
	maxTok := sc.MaxTokens
	if maxTok <= 0 {
		maxTok = scheduleDefaultTokens
	}
	if sc.Kind == scheduleKindAsk {
		ctx, cancel := context.WithTimeout(ctx, scheduleAskTimeout)
		defer cancel()
		opts := Map{"num_predict": float64(min(maxTok, scheduleMaxTokens))}
		if sc.Temperature != nil {
			opts["temperature"] = *sc.Temperature
		}
		res, jid, p, c, e := g.completeOnce(ctx, key, need, sc.Model, msgs, nil, opts, true)
		if e != nil {
			return scheduleOutcome{failed: e.code, tokens: p + c}
		}
		return scheduleOutcome{text: answerText(res), jobID: jid, tokens: p + c}
	}
	return g.scheduleAgentRun(ctx, sc, key, need, msgs, maxTok)
}

// scheduleReadTools are the tools of a plan run: the "review" bundle, minus anything that could wait for an
// approval, reach the internet or run code (S1 option B: writes are refused, not asked).
func (g *Gateway) scheduleReadTools() []any {
	var out []any
	if b, known := bundleByName("review"); known {
		for _, n := range b.Tools {
			t, known := workspaceTools[n]
			if !known || toolNeedsApproval(t) || t.Net || t.Exec || t.Kind == toolKindSandbox || t.Kind == toolKindConnector || t.Kind == toolKindPeer {
				continue
			}
			if _, _, e := g.parseRunTools(append(append([]any{}, out...), n)); e == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

// scheduleWriteTools are the tools of an auto run: reading plus file writes; no commands, web or connectors.
func (g *Gateway) scheduleWriteTools() []any {
	list := []any{}
	for _, n := range []string{"list_files", "read_file", "search_text", "find_files", "write_file", "make_directory", "replace_in_file"} {
		if _, _, e := g.parseRunTools(append(append([]any{}, list...), n)); e == nil {
			list = append(list, n)
		}
	}
	return list
}

// scheduleAgentRun starts a plan or auto agent run for sc and waits for it, deciding its approvals:
// plan refuses every one; auto approves only what autoApprovePending lets through with the guard on.
func (g *Gateway) scheduleAgentRun(ctx context.Context, sc *schedule, key *APIKey, need Trust, msgs []Map, maxTok int) scheduleOutcome {
	tools := g.scheduleReadTools()
	if sc.Kind == scheduleKindAuto {
		tools = g.scheduleWriteTools()
	}
	if len(tools) == 0 {
		return scheduleOutcome{failed: "tools_unavailable"}
	}
	ms := make([]any, 0, len(msgs))
	for _, m := range msgs {
		ms = append(ms, m)
	}
	body := Map{"project_id": sc.ProjectID, "model": sc.Model, "messages": ms, "tools": tools,
		"max_tokens": float64(min(maxTok, scheduleMaxTokens, max(1, g.Cfg.MaxOutputTokens)))}
	if sc.Temperature != nil {
		body["temperature"] = *sc.Temperature
	}
	// The run keeps the schedule's trust floor: the synthetic request carries it as X-P2P-Trust, which can only
	// raise the key's level (trust.go requiredTrust).
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/v1/agents/runs", nil)
	if err != nil {
		return scheduleOutcome{failed: "internal"}
	}
	req.Header.Set("X-P2P-Trust", need.String())
	run, e := g.startRunFromBody(req, key, body)
	if e != nil {
		return scheduleOutcome{failed: e.code}
	}
	ctx, cancel := context.WithTimeout(ctx, scheduleAgentTimeout)
	defer cancel()
	held := ""
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		_, terminal, changed := g.agents.watch(run.ID)
		if terminal {
			break
		}
		if p := g.agents.pendingApproval(run.ID); p != nil {
			if sc.Kind == scheduleKindPlan {
				// SECURITY: a plan schedule is read-only; anything that asks is refused (S1 option B).
				_, _ = g.agents.decide(run.ID, p.ID, approvalRejected, "")
			} else if _, _, why, approved := g.autoApprovePending(run.ID, true); !approved && why != "" {
				held = why // left for a person; the run's approval timeout ends it if nobody answers
			}
		}
		select {
		case <-ctx.Done():
			g.agents.cancel(run.ID, errAgentCancelled)
			return scheduleOutcome{failed: "timeout", runID: run.ID, held: held}
		case <-changed:
		case <-tick.C:
		}
	}
	r := g.agents.peek(run.ID)
	if r == nil {
		return scheduleOutcome{failed: "run_lost", runID: run.ID}
	}
	out := scheduleOutcome{text: r.Result, runID: r.ID, writes: r.Writes, tokens: r.PromptTokens + r.CompletionTokens, held: held}
	if r.State != agentCompleted {
		out.failed = "run_" + r.State
	}
	return out
}

// ---- operations used by the routes (schedules_api.go)

var errScheduleNotFound = errors.New("no such schedule")

// get returns keyID's schedule id. SECURITY: another key's schedule is "not found" (CWE-639).
func (s *scheduleStore) getLocked(keyID, id string) (*schedule, error) {
	sc := s.byID[id]
	if !scheduleIDRe.MatchString(id) || sc == nil || sc.KeyID != keyID {
		return nil, errScheduleNotFound
	}
	return sc, nil
}

// create stores a new schedule for keyID after the per-key and gateway caps.
func (s *scheduleStore) create(keyID string, sc *schedule, t *scheduleText, maxPerKey int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.keys[keyID]
	if d == nil {
		d = &scheduleKeyData{Version: scheduleFileVersion, KeyID: keyID}
	}
	if len(d.Schedules) >= maxPerKey {
		return errors.New("too many schedules for this key")
	}
	if len(s.byID) >= scheduleMaxTotal {
		return errors.New("this gateway holds the most schedules it allows")
	}
	sc.ID = "sch_" + randHex(16)
	sc.KeyID = keyID
	if err := s.setText(sc, t); err != nil {
		return err
	}
	s.keys[keyID] = d
	d.Schedules = append(d.Schedules, sc)
	s.byID[sc.ID] = sc
	s.saveKeyLocked(keyID)
	return nil
}

// removeLocked deletes a schedule and its inbox. Caller holds s.mu.
func (s *scheduleStore) removeLocked(sc *schedule) {
	d := s.keys[sc.KeyID]
	if d != nil {
		kept := d.Schedules[:0]
		for _, x := range d.Schedules {
			if x != sc {
				kept = append(kept, x)
			}
		}
		d.Schedules = kept
	}
	for _, r := range sc.Results {
		s.inboxBytes -= r.Size
	}
	delete(s.byID, sc.ID)
	s.saveKeyLocked(sc.KeyID)
}

// stats are the admin counts: never text, never key ids (CWE-200, CWE-532).
func (s *scheduleStore) stats() Map {
	s.mu.Lock()
	defer s.mu.Unlock()
	states, kinds, trusts := Map{}, Map{}, Map{}
	waiting := 0
	for _, sc := range s.byID {
		states[sc.State] = intOf(states[sc.State]) + 1
		kinds[sc.Kind] = intOf(kinds[sc.Kind]) + 1
		trusts[sc.Trust] = intOf(trusts[sc.Trust]) + 1
		waiting += len(sc.Results)
	}
	storage := "sealed"
	if s.aead == nil {
		storage = "plain"
	}
	return Map{"object": "schedules.stats", "schedules": len(s.byID), "keys": len(s.keys), "states": states, "kinds": kinds,
		"trust": trusts, "answers_waiting": waiting, "inbox_bytes": s.inboxBytes, "running": s.running,
		"paused_all": s.gw.PausedAll, "auto_projects": len(s.gw.Auto), "storage": storage}
}
