package gateway

// experience_share.go -- sharing experience records between gateways through a federation hub
// (docs/features/network-self-training.md section 2.1b, ADR-023 slice S3).
//
// Three parties, three opt-ins, all off by default:
//
//	sender   (member, GATEWAY_EXPERIENCE_SHARE)          POST /v1/member/experience {accept, records[]}
//	hub      (GATEWAY_FEDERATION_HUB_EXPERIENCE)         checks every record, stamps where it came from, relays it
//	receiver (member, GATEWAY_EXPERIENCE_ACCEPT_TRUST)   signed command fed_experience {from, from_trust, records[]}
//
// What travels: `route`, `recipe` and `antipattern` records in a closed shape (wire form below): a task type from
// the fixed menu, an operating-system label in a fixed grammar (no image name), a model name, tool names from this
// gateway's own tool registry, four counts and an origin level. A `fact` is free text written by a person and is NOT
// shared in this slice.
//
// Inputs / trust boundaries: a member's records are untrusted to the hub; the hub's command is verified by the
// receiver (pinned hub key, as fed_infer) and its records are still untrusted data: checked again, stored apart
// from the receiver's own records, never merged into them, never read into a prompt by this slice.
//
// Security controls:
//   - closed wire shape, checked by the SAME function on the hub and on the receiver: unknown key, wrong type,
//     value outside its menu, grammar or range refuses the record (CWE-20). Menus wherever a menu exists (task type,
//     OS family, CPU architecture, tool names), so a record has no room for a sentence (OWASP LLM01). What stays
//     open is one distro word and the model name (no spaces): a consumer may compare them with values this gateway
//     already knows, and must never copy them into a prompt;
//   - the sender cuts the image name off its label before sending (an operator's image names stay home, CWE-200);
//   - provenance comes from the hub, not from the sender: `from` is derived from the authenticated member id and
//     the origin level is lowered to the member's level at the hub; the receiver lowers it again to `from_trust`
//     and drops records below GATEWAY_EXPERIENCE_ACCEPT_TRUST (CWE-345, CWE-807, NIST AC-4);
//   - foreign evidence REPLACES the last value from that origin and is never added, so resending a record cannot
//     inflate it (replay, CWE-294); counts are capped;
//   - bounded everywhere: 32 records per call, one call per member per minute at the hub, a rotating batch every
//     10 minutes from a sender, at most 8 waiting record commands per receiver so inference commands always have
//     room, a per-origin cap and a total cap on the receiver, where the oldest records go first because foreign
//     evidence is a claim, not a measurement (CWE-400, CWE-770);
//   - only a gateway's own records are sent: a received record is never passed on (no loops, no amplification);
//   - the hub keeps no records (stateless relay) and logs counts only (CWE-532).
// Dependencies: Go standard library only.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	expShareMaxRecords = 32      // records per member call and per fed_experience command
	expShareMaxCount   = 1000000 // cap of each evidence count on the wire
	expShareMaxBody    = 128 << 10

	hubExpMinInterval = 60 * time.Second // least time between two experience calls of one member
	hubExpFanout      = 64               // most members one call is relayed to
	// hubExpMaxQueued is how full a member's command queue (hubMaxQueued, 64) may be for another fed_experience to
	// be added: records are background traffic and must never crowd out fed_infer or fed_cancel (CWE-400).
	hubExpMaxQueued = 8

	fedExperienceEvery = 10 * time.Minute // how often a member sends its next batch (and says whether it accepts)
)

var (
	// expFromRe is the origin the hub stamps: "m-" and the first 12 hex characters of the member id.
	expFromRe = regexp.MustCompile(`^m-[0-9a-f]{12}$`)
	// expShareKinds are the kinds that travel. `fact` (free text) stays local in this slice.
	expShareKinds = map[string]bool{"route": true, "recipe": true, "antipattern": true}
	// expDistroRe is the one open word of a shared label: a distro name as nodes report it (platform_caps.go),
	// starting with a letter.
	expDistroRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,31}$`)
	// expWireArch is the menu of CPU architectures a shared label may end with (Go and uname spellings).
	expWireArch = map[string]bool{"amd64": true, "x86_64": true, "arm64": true, "aarch64": true, "386": true, "i386": true,
		"i686": true, "x86": true, "arm": true, "armv6l": true, "armv7l": true, "riscv64": true, "ppc64": true, "ppc64le": true,
		"s390x": true, "loong64": true, "mips": true, "mipsle": true, "mips64": true, "mips64le": true}
)

// wireEnvOK checks the environment label of a shared record: empty (unknown) or exactly
// `family [distro] [version] arch`, single spaces, as missions_environment.go writes it without the image part.
//
// SECURITY: a grammar, not a character class (CWE-20, OWASP LLM01): the family and the architecture come from fixed
// menus, the version is digits and dots, and the only open token is one distro word of at most 32 characters.
func wireEnvOK(label string) bool {
	if label == "" {
		return true
	}
	t := strings.Split(label, " ")
	if len(t) < 2 || len(t) > 4 || !platOSFamilies[t[0]] || !expWireArch[t[len(t)-1]] {
		return false
	}
	switch mid := t[1 : len(t)-1]; len(mid) {
	case 0:
		return true
	case 1:
		return expDistroRe.MatchString(mid[0]) || platVersionRe.MatchString(mid[0])
	default:
		return expDistroRe.MatchString(mid[0]) && platVersionRe.MatchString(mid[1])
	}
}

// wireEnv turns one of this gateway's own labels into the shared form: the image part (` (image name:tag)`) is cut
// off, because image names are the operator's own and say nothing to another network. ok is false when what is left
// does not fit the grammar; such a record stays home.
func wireEnv(label string) (string, bool) {
	if i := strings.Index(label, " (image "); i >= 0 {
		label = label[:i]
	}
	return label, wireEnvOK(label)
}

// expAcceptLevel reads GATEWAY_EXPERIENCE_ACCEPT_TRUST: "trusted" or "public" is the lowest origin level stored;
// anything else, "none" included, means nothing is accepted (fail closed).
func expAcceptLevel(c Config) (string, bool) {
	if c.ExperienceAcceptTrust == "trusted" || c.ExperienceAcceptTrust == "public" {
		return c.ExperienceAcceptTrust, true
	}
	return "", false
}

// lowerTrust returns the lower of two origin levels (public < trusted < private).
func lowerTrust(a, b string) string {
	if trustRank(b) < trustRank(a) {
		return originTrustOf(b)
	}
	return originTrustOf(a)
}

// parseSharedRecord checks one record in wire form and returns it as a store record. The hub and the receiver both
// call it; nothing else may turn outside data into an expRecord.
//
// SECURITY: allow-list validation of every field (CWE-20). A record is refused whole on any deviation: an unknown
// or missing key, a kind that does not travel, a task type outside the menu, a label outside the grammar
// (wireEnvOK), a model name outside its pattern, a body that is not exactly the kind's shape, a tool name this
// gateway's registry does not know, a count that is not a whole number from 0 to 1,000,000, an unknown origin
// level, or a credential-shaped string.
func parseSharedRecord(v any) (*expRecord, bool) {
	m, isMap := v.(Map)
	if !isMap || len(m) != 8 {
		return nil, false
	}
	ver, okV := m["v"].(float64)
	kind, okK := m["kind"].(string)
	tt, okT := m["task_type"].(string)
	env, okE := m["environment"].(string)
	model, okM := m["model"].(string)
	body, okB := m["body"].(Map)
	evid, okEv := m["evidence"].(Map)
	origin, okO := m["origin_trust"].(string)
	if !okV || !okK || !okT || !okE || !okM || !okB || !okEv || !okO || ver != expVersion ||
		!expShareKinds[kind] || !expTaskTypes[tt] || !wireEnvOK(env) ||
		(model != "" && (len(model) > 120 || !modelNameRe.MatchString(model))) ||
		(origin != "private" && origin != "trusted" && origin != "public") {
		return nil, false
	}
	for _, re := range guardSecretRes { // SECURITY: a label that looks like a credential never travels (CWE-200)
		if re.MatchString(env) || re.MatchString(model) {
			return nil, false
		}
	}
	clean := Map{}
	if kind == "route" {
		if len(body) != 0 {
			return nil, false
		}
	} else {
		list, isList := body["tools"].([]any)
		if len(body) != 1 || !isList || len(list) < 1 || len(list) > expMaxToolSteps {
			return nil, false
		}
		tools := make([]any, 0, len(list))
		for _, x := range list {
			name, isStr := x.(string)
			// SECURITY: a tool name must be one this gateway's registry holds: a closed menu, not a pattern, so
			// a made-up name cannot carry words (OWASP LLM01). A newer sender's tools are refused until this
			// gateway knows them.
			if _, known := workspaceTools[name]; !isStr || !known || !toolNameRe.MatchString(name) {
				return nil, false
			}
			tools = append(tools, name)
		}
		clean["tools"] = tools
	}
	if len(evid) != 4 {
		return nil, false
	}
	count := func(k string) (int, bool) {
		f, isNum := evid[k].(float64)
		return int(f), isNum && f >= 0 && f <= expShareMaxCount && f == math.Trunc(f)
	}
	seen, ok1 := count("seen")
	passed, ok2 := count("passed")
	failed, ok3 := count("failed")
	used, ok4 := count("used")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return nil, false
	}
	return &expRecord{V: expVersion, Kind: kind, TaskType: tt, Environment: env, Model: model, Body: clean,
		Evidence: expEvidence{Seen: seen, Passed: passed, Failed: failed, Used: used}, OriginTrust: origin}, true
}

// sharedRecordWire is the wire form of a record: the eight keys parseSharedRecord expects, nothing else (no id, no
// times, no gateway id: the receiver derives the id from the content and takes the origin from the hub).
func sharedRecordWire(r *expRecord) Map {
	body := Map{}
	if tools, has := r.Body["tools"]; has {
		body["tools"] = tools
	}
	clamp := func(n int) int { return max(0, min(n, expShareMaxCount)) }
	return Map{"v": expVersion, "kind": r.Kind, "task_type": r.TaskType, "environment": r.Environment, "model": r.Model,
		"body": body, "evidence": Map{"seen": clamp(r.Evidence.Seen), "passed": clamp(r.Evidence.Passed),
			"failed": clamp(r.Evidence.Failed), "used": clamp(r.Evidence.Used)}, "origin_trust": originTrustOf(r.OriginTrust)}
}

// ---- store: this gateway's batches and the foreign records

// shareBatch returns the next up to n of this gateway's OWN records in wire form. It walks the wire view of the
// store in id order and starts again at the beginning when it reaches the end, so every record is sent once per
// round. It also returns where the round stood before, so a batch the hub did not take can be offered again
// (rewindShare).
//
// The wire view: each label loses its image part (wireEnv); records that become the same on the wire are one record
// with their counts summed and the lowest of their origin levels; a record that would not pass the wire check (a
// label outside the grammar, a tool another gateway cannot know) is left out.
//
// SECURITY: what leaves is checked with the receiver's own rules, after a JSON round trip, so a record the other
// side would refuse is never sent and a local record of an odd shape cannot leak (CWE-20, CWE-200).
func (s *experienceStore) shareBatch(n int) (batch []Map, before string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before = s.cursor
	view := map[string]*expRecord{}
	for _, r := range s.f.Records {
		env, okEnv := wireEnv(r.Environment)
		if !expShareKinds[r.Kind] || !okEnv {
			continue
		}
		local := *r
		local.Environment = env
		var back Map
		if b, err := json.Marshal(sharedRecordWire(&local)); err != nil || json.Unmarshal(b, &back) != nil {
			continue
		}
		rec, okRec := parseSharedRecord(back)
		if !okRec {
			continue
		}
		id, err := expIdentity(rec)
		if err != nil {
			continue
		}
		if cur := view[id]; cur != nil {
			cur.Evidence.Seen += rec.Evidence.Seen
			cur.Evidence.Passed += rec.Evidence.Passed
			cur.Evidence.Failed += rec.Evidence.Failed
			cur.Evidence.Used += rec.Evidence.Used
			cur.OriginTrust = lowerTrust(cur.OriginTrust, rec.OriginTrust)
			continue
		}
		rec.ID = id
		view[id] = rec
	}
	ids := make([]string, 0, len(view))
	for id := range view {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	start := sort.SearchStrings(ids, s.cursor)
	if start < len(ids) && ids[start] == s.cursor {
		start++ // the record the last batch ended with
	}
	out := []Map{}
	for i := 0; i < len(ids) && len(out) < n; i++ {
		id := ids[(start+i)%len(ids)]
		s.cursor = id
		out = append(out, sharedRecordWire(view[id])) // clamps the summed counts
	}
	return out, before
}

// rewindShare puts the round back to where it stood before a batch the hub did not take.
func (s *experienceStore) rewindShare(before string) {
	s.mu.Lock()
	s.cursor = before
	s.mu.Unlock()
}

func (s *experienceStore) loadForeign() error {
	b, err := os.ReadFile(s.fpath)
	if errors.Is(err, os.ErrNotExist) {
		s.ff = expFile{Version: expVersion}
		return nil
	}
	if err != nil {
		return err
	}
	// SECURITY: fail closed like the own store (CWE-636): the operator removes a damaged file on purpose.
	if len(b) > 64<<20 || json.Unmarshal(b, &s.ff) != nil || s.ff.Version != expVersion {
		return errors.New("the foreign experience file is damaged")
	}
	kept := s.ff.Records[:0]
	for _, r := range s.ff.Records {
		// Every stored record must still pass the wire check and carry a hub-stamped origin.
		if r == nil || !expFromRe.MatchString(r.GatewayID) {
			continue
		}
		var back Map
		if raw, err := json.Marshal(sharedRecordWire(r)); err != nil || json.Unmarshal(raw, &back) != nil {
			continue
		}
		chk, okRec := parseSharedRecord(back)
		if !okRec {
			continue
		}
		id, err := expIdentity(chk)
		key := r.GatewayID + "/" + id
		if err != nil || id != r.ID || s.byForeign[key] != nil {
			continue
		}
		s.byForeign[key] = r
		kept = append(kept, r)
	}
	s.ff.Records = kept
	return nil
}

func (s *experienceStore) saveForeignLocked() {
	b, err := json.Marshal(&s.ff)
	if err == nil {
		err = writeFileAtomic(s.fpath, b) // SECURITY: 0600 temp file, then rename (CWE-377, CWE-732)
	}
	if err != nil {
		log.Printf("experience: saving the foreign records failed")
	}
}

// foreignCaps are the most foreign records kept in total and from one origin: one member can fill at most a quarter
// of the foreign store (never less than 100 records), so it cannot push the others' records out.
func (s *experienceStore) foreignCaps() (total, perOrigin int) {
	total = s.g.Cfg.ExperienceMaxRecords
	return total, max(100, total/4)
}

// addForeign stores records another gateway shared, as relayed by the hub. from is the hub-stamped origin; each
// record's OriginTrust was already lowered by the caller. It returns how many records were stored or refreshed.
//
// SECURITY: foreign records live in their own list and file. They never merge into this gateway's records, never
// change their evidence and cannot evict them. Evidence is replaced, not added (CWE-294). When a cap is reached the
// records refreshed longest ago go first, whatever evidence they claim (CWE-770, CWE-807).
func (s *experienceStore) addForeign(from string, recs []*expRecord) int {
	if !expFromRe.MatchString(from) || len(recs) == 0 {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().Unix()
	stored := 0
	for _, r := range recs {
		r.V = expVersion // as add does: the id is always computed over the current version
		id, err := expIdentity(r)
		if err != nil {
			continue
		}
		key := from + "/" + id
		cur := s.byForeign[key]
		if cur == nil {
			r.ID, r.GatewayID, r.IssuedAt = id, from, now
			s.byForeign[key] = r
			s.ff.Records = append(s.ff.Records, r)
			cur = r
		}
		cur.Evidence, cur.OriginTrust, cur.ExpiresAt = r.Evidence, r.OriginTrust, now+expMaxLifetimeS
		stored++
	}
	s.pruneForeignLocked(now)
	s.saveForeignLocked()
	return stored
}

func (s *experienceStore) pruneForeignLocked(now int64) {
	total, perOrigin := s.foreignCaps()
	// Newest refresh first; ties broken by key so the outcome does not depend on arrival order.
	sort.SliceStable(s.ff.Records, func(i, j int) bool {
		a, b := s.ff.Records[i], s.ff.Records[j]
		if a.ExpiresAt != b.ExpiresAt {
			return a.ExpiresAt > b.ExpiresAt
		}
		return a.GatewayID+"/"+a.ID < b.GatewayID+"/"+b.ID
	})
	kept := s.ff.Records[:0]
	perFrom := map[string]int{}
	for _, r := range s.ff.Records {
		if r.ExpiresAt <= now || len(kept) >= total || perFrom[r.GatewayID] >= perOrigin {
			delete(s.byForeign, r.GatewayID+"/"+r.ID)
			continue
		}
		perFrom[r.GatewayID]++
		kept = append(kept, r)
	}
	s.ff.Records = kept
}

// listForeign returns copies of the foreign records matching the filters (empty = any), newest refresh first.
func (s *experienceStore) listForeign(kind, taskType string, limit int) ([]expRecord, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []expRecord{}
	for _, r := range s.ff.Records {
		if (kind == "" || r.Kind == kind) && (taskType == "" || r.TaskType == taskType) {
			out = append(out, *r)
		}
	}
	total := len(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, total
}

// foreignCounts is the overview of foreign records: how many, and from how many origins.
func (s *experienceStore) foreignCounts() Map {
	s.mu.Lock()
	defer s.mu.Unlock()
	by := map[string]int{}
	for _, r := range s.ff.Records {
		by[r.GatewayID]++
	}
	total, perOrigin := s.foreignCaps()
	return Map{"total": len(s.ff.Records), "by_origin": by, "max_records": total, "max_per_origin": perOrigin}
}

// removeOrigin deletes every record one origin shared (admin API). It returns how many were removed.
func (s *experienceStore) removeOrigin(from string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.ff.Records[:0]
	removed := 0
	for _, r := range s.ff.Records {
		if r.GatewayID == from {
			delete(s.byForeign, r.GatewayID+"/"+r.ID)
			removed++
			continue
		}
		kept = append(kept, r)
	}
	s.ff.Records = kept
	if removed > 0 {
		s.saveForeignLocked()
	}
	return removed
}

// ---- hub: POST /v1/member/experience

// experience takes a member's batch, checks it and relays what passed to the other members that accept records.
//
// SECURITY: only an approved member with a live session is heard (NIST AC-3); one call per member per minute
// (CWE-770); every record goes through parseSharedRecord; the origin (`from`) and the highest possible origin level
// (`from_trust`) are set by the hub from its own member file, never taken from the sender (CWE-345); nothing is
// stored at the hub and only counts are logged.
func (h *fedHub) experience(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	l, e := h.session(r, ip)
	if e != nil {
		return e
	}
	if !h.g.Cfg.FederationHubExperience {
		return newErr(403, "this hub does not relay experience records", "experience_relay_off")
	}
	b, e := h.g.readBodyLimit(w, r, expShareMaxBody)
	if e != nil {
		return e
	}
	accept, okA := b["accept"].(bool)
	list, okL := b["records"].([]any)
	if len(b) != 2 || !okA || !okL || len(list) > expShareMaxRecords {
		h.mu.Lock()
		h.statsLocked(l.memberID).InvalidRecords++
		h.mu.Unlock()
		return newErr(400, "invalid experience batch", "invalid_request")
	}
	h.mu.Lock()
	mem, known := h.members[l.memberID]
	if !known || mem.Status != "approved" {
		h.mu.Unlock()
		return newErr(403, "the member is not approved", "not_approved")
	}
	now := h.now()
	if wait := hubExpMinInterval - now.Sub(l.lastExp); !l.lastExp.IsZero() && wait > 0 {
		h.mu.Unlock()
		e := newErr(429, "experience batches are limited to one a minute", "rate_limit_exceeded")
		e.retry = math.Ceil(wait.Seconds())
		return e
	}
	l.lastExp, l.acceptExp = now, accept
	h.mu.Unlock()

	from := "m-" + l.memberID[:12]
	out := make([]Map, 0, len(list))
	refused := 0
	for _, x := range list {
		rec, okRec := parseSharedRecord(x)
		if !okRec {
			refused++
			continue
		}
		rec.OriginTrust = lowerTrust(rec.OriginTrust, mem.Trust) // a public member cannot vouch for trusted work
		out = append(out, sharedRecordWire(rec))
	}
	relayed := 0
	h.mu.Lock()
	if len(out) > 0 {
		ids := make([]string, 0, len(h.links))
		for id := range h.links {
			ids = append(ids, id)
		}
		sort.Strings(ids) // a stable order, so the fan-out cap does not favour whoever the map yields first
		for _, id := range ids {
			ol := h.links[id]
			if ol == l || !ol.acceptExp || h.members[id].Status != "approved" || relayed >= hubExpFanout ||
				len(ol.queue) >= hubExpMaxQueued { // a member that is behind gets these records in a later round
				continue
			}
			if _, _, queued := h.enqueueLocked(ol, "fed_experience", Map{"from": from, "from_trust": mem.Trust, "records": out}, false); queued {
				relayed++
				h.statsLocked(id).ExperienceOut += int64(len(out))
			}
		}
	}
	st := h.statsLocked(l.memberID)
	st.ExperienceIn += int64(len(out))
	st.ExperienceRefused += int64(refused)
	h.mu.Unlock()
	if len(out) > 0 || refused > 0 {
		h.audit("experience_relayed", l.memberID, Map{"records": len(out), "refused": refused, "members": relayed})
	}
	send(w, 200, Map{"accepted": len(out), "refused": refused, "relayed_to": relayed}, nil)
	return nil
}

// ---- member: sending and receiving

// experienceWanted says what this member does with experience records: send its own, store others'.
func (m *fedMember) experienceWanted() (share, accept bool) {
	if m.g.experience == nil {
		return false, false
	}
	_, accept = expAcceptLevel(m.g.Cfg)
	return m.g.Cfg.ExperienceShare, accept
}

// shareExperience runs after a successful heartbeat. At most every fedExperienceEvery it tells the hub whether this
// member accepts records and, when sharing is on, sends the next batch of its own records. A hub that does not
// relay (an older hub answers 404, a hub with the relay off answers experience_relay_off) is not asked again in
// this session. Any other refusal (not approved yet, rate limit, a link error) is tried again after a minute.
//
// SECURITY: opt-in (both settings default off); only this gateway's own records are sent, in the closed wire shape;
// the hub's answer is read as three numbers and nothing else (CWE-20); hub text is never logged (CWE-117).
func (m *fedMember) shareExperience(ctx context.Context, tok string) {
	share, accept := m.experienceWanted()
	if !share && !accept {
		return
	}
	now := m.now()
	m.mu.Lock()
	if m.expOffSession == tok || now.Before(m.expNext) {
		m.mu.Unlock()
		return
	}
	m.expNext = now.Add(fedExperienceEvery)
	m.mu.Unlock()
	recs, before := []Map{}, ""
	if share {
		recs, before = m.g.experience.shareBatch(expShareMaxRecords)
	}
	// retry: the hub did not take the call (link error, not approved yet, rate limit). The same batch is offered
	// again after a minute, the hub's own limit, instead of after the full ten.
	retry := func() {
		if share {
			m.g.experience.rewindShare(before)
		}
		m.mu.Lock()
		m.expNext = now.Add(hubExpMinInterval)
		m.mu.Unlock()
	}
	st, data, err := m.call(ctx, "/v1/member/experience", tok, Map{"accept": accept, "records": recs}, 4<<10)
	if err != nil {
		retry() // the link error itself is reported by the heartbeat path
		return
	}
	var ans struct {
		Accepted  int `json:"accepted"`
		Refused   int `json:"refused"`
		RelayedTo int `json:"relayed_to"`
		Error     struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &ans)
	switch {
	case st == 200:
		m.mu.Lock()
		m.counts.ExperienceShared += int64(max(0, min(ans.Accepted, len(recs))))
		m.mu.Unlock()
		if len(recs) > 0 {
			m.audit("experience_shared", "", "", Map{"records": len(recs), "accepted": max(0, min(ans.Accepted, len(recs))),
				"members": max(0, min(ans.RelayedTo, hubExpFanout))})
		}
	case st == 404 || (st == 403 && ans.Error.Code == "experience_relay_off"):
		m.mu.Lock()
		m.expOffSession = tok
		m.mu.Unlock()
		m.audit("experience_unavailable", "", "", Map{"code": "hub_does_not_relay"})
	default:
		retry()
	}
}

// acceptExperience handles a verified fed_experience command: records another member shared, relayed by the hub.
//
// SECURITY: refused unless this gateway opted in (GATEWAY_EXPERIENCE and GATEWAY_EXPERIENCE_ACCEPT_TRUST); the body
// may hold exactly from, from_trust and records; every record is checked again with parseSharedRecord (the hub is
// trusted for where a record came from, not for its shape); a record's origin level is lowered to the sending
// member's level and dropped when below the accepted level (NIST AC-4, CWE-807). Stored apart from own records.
func (m *fedMember) acceptExperience(cid string, body any) {
	level, accept := expAcceptLevel(m.g.Cfg)
	if m.g.experience == nil || !accept {
		m.refuse(cid, "", "experience_off", "this member does not accept experience records")
		return
	}
	b, _ := body.(Map)
	from, _ := b["from"].(string)
	fromTrust, _ := b["from_trust"].(string)
	list, okL := b["records"].([]any)
	if len(b) != 3 || !expFromRe.MatchString(from) || (fromTrust != "trusted" && fromTrust != "public") || !okL || len(list) > expShareMaxRecords {
		m.refuse(cid, "", "invalid_request", "invalid fed_experience body")
		return
	}
	keep := make([]*expRecord, 0, len(list))
	invalid, below := 0, 0
	for _, x := range list {
		rec, okRec := parseSharedRecord(x)
		if !okRec {
			invalid++
			continue
		}
		rec.OriginTrust = lowerTrust(rec.OriginTrust, fromTrust)
		if trustRank(rec.OriginTrust) < trustRank(level) {
			below++
			continue
		}
		keep = append(keep, rec)
	}
	stored := m.g.experience.addForeign(from, keep)
	m.mu.Lock()
	m.counts.ExperienceReceived += int64(stored)
	m.counts.ExperienceRefused += int64(invalid + below)
	m.mu.Unlock()
	m.audit("experience_received", cid, "", Map{"from": from, "stored": stored, "invalid": invalid, "below_trust": below})
}
