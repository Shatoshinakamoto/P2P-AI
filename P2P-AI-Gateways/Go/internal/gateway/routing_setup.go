package gateway

// routing_setup.go — ADR-039 M9 (plan docs/features/multi-upstream-dev-orchestrators-plan.md section 5b, Part G): the
// owner's routing setup file of a gateway (usually a Dev-Orchestrator). It holds TWO routing setups side by side and a
// small pool picker:
//
//	routing.ollama  9router-style combos over plain Ollama nodes: ordered model lists with fallback, tiers (own nodes,
//	                slot nodes, standby nodes), per-combo request and token budgets, RTK tool-output compression.
//	routing.nexus   combos over NEXUS nodes (nexus-proxy, nexus-native, swarm entry), plus which Nexus-only request
//	                fields may pass through and whether the mid-prompt injection relay is on (routing_inject.go).
//	picker          which combo a "combo:auto" request uses: rules, "nexus first", or the local decision model (M10,
//	                routing_decider.go) with rules as the fallback.
//
// 9Router (github.com/decolua/9Router, MIT) is credited for the idea of combos and RTK; no code is copied. The Go
// gateway is the only gateway (ADR-031), so this is built in Go inside it.
//
// Clients use a combo by naming it as the model: "combo:<name>" (or "combo:auto" for the pool picker). Execution is
// in routing_combos.go; this file only parses, stores and serves the setup.
//
// Routes (admin; under /v1/admin so adminGuard checks the key first):
//
//	GET  /v1/admin/routing/setup          the setup, its sha256, and the decision model's status
//	PUT  /v1/admin/routing/setup          validate and replace it (atomic owner-only write, then hot swap)
//	POST /v1/admin/routing/setup/check    validate only (dry run, changes nothing)
//	POST /v1/admin/routing/dry-run        "where would this prompt go and why" (routing_combos.go)
//
// Settings: GATEWAY_ROUTING_SETUP_FILE (optional path). Unset = no setup and no combos (every route answers 404 and
// "combo:" models are unknown), so the feature is off unless the owner picks a file. A file that exists but does not
// parse stops the gateway at start (fail closed: a broken routing file must not silently route differently).
//
// Inputs / trust boundary: the setup JSON is owner text from an admin request or the owner's file and is still treated
// as untrusted (CWE-20). Outputs: the parsed setup used by routing_combos.go; JSON answers to admin requests.
// Security controls:
//   - closed shape (CWE-20): DisallowUnknownFields, fixed version, allow-listed names (^[a-z0-9][a-z0-9-]{0,31}$),
//     model names checked against the gateway's model-name rule, no control characters (CWE-93, CWE-117);
//   - bounded (CWE-400, CWE-770): 64 KiB file/body, 32 combos per setup, 8 models per combo, 16 picker rules, budget
//     ranges capped;
//   - a combo can only NARROW routing: it chooses among nodes that trust, approval, licence and requirement filters
//     already allow, and its tiers only drop or reorder those (NIST AC-4, AC-6); a combo in one setup can never
//     reach a node of the other pool (pool filter in routing_combos.go);
//   - the decision model URL must be a loopback address, so prompts sent to it never leave the owner's computer
//     (CWE-200, CWE-918);
//   - the file is written owner-only and atomically (writeFileAtomic, CWE-732, CWE-367); writes are admin writes and
//     audited by admin_observe.go (NIST AU-2).
// Dependencies: Go standard library only.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	routingSetupVersion   = 1
	routingSetupMaxBytes  = 64 << 10
	routingMaxCombos      = 32
	routingMaxModels      = 8
	routingMaxRules       = 16
	routingMaxReqPerMin   = 100000
	routingMaxTokPerHour  = 1 << 40
	routingRTKMinChars    = 1000
	routingRTKMaxChars    = 200000
	routingRTKDefault     = 8000
	routingComboPrefix    = "combo:"
	routingAutoCombo      = "auto"
	routingSetupRoute     = "/v1/admin/routing/setup"
	routingDryRunRoute    = "/v1/admin/routing/dry-run"
	routingDeciderMinConf = 0.5
	routingDeciderMaxMS   = 30000
	routingMaxDeciders    = 4
	routingMaxDescChars   = 200
)

// routingNameRe is the allow-list for combo names (also safe in URLs, logs and headers).
var routingNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// routingModelRe is the allow-list for model names in combos (Ollama-style names with tags and namespaces).
var routingModelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

// Tier names a combo may list (routing_combos.go nodeRouteTier).
const (
	routeTierOwn     = "own"
	routeTierSlot    = "slot"
	routeTierStandby = "standby"
)

// Nexus-only request fields a setup may let through (only to nodes advertising the matching feature).
var routingNexusFields = map[string]bool{"nexus_inject": true}

// RoutingCombo is one combo: an ordered list of models tried in order (fallback on refusal, timeout or no capacity,
// never after the first token), restricted to some tiers and bounded by budgets.
type RoutingCombo struct {
	Name string `json:"name"`
	// Description is shown in the IDE and given to the decision model as the option's description.
	Description string   `json:"description,omitempty"`
	Models      []string `json:"models"`
	// Tiers lists the node tiers this combo may use, in preference order; empty = own, slot, standby.
	Tiers []string `json:"tiers,omitempty"`
	// MaxRequestsPerMinute and MaxTokensPerHour are budgets for the whole combo (0 = none).
	MaxRequestsPerMinute int   `json:"max_requests_per_minute,omitempty"`
	MaxTokensPerHour     int64 `json:"max_tokens_per_hour,omitempty"`
	// RTK turns on tool-output compression and duplicate-block removal (routing_rtk.go); RTKMaxToolChars caps one
	// tool output after compression (0 = routingRTKDefault).
	RTK             bool `json:"rtk,omitempty"`
	RTKMaxToolChars int  `json:"rtk_max_tool_chars,omitempty"`
}

// RoutingPool is one of the two setups.
type RoutingPool struct {
	Combos []RoutingCombo `json:"combos"`
	// PassFields (nexus setup only) lists the Nexus-only request fields that may reach nodes advertising the feature.
	PassFields []string `json:"pass_fields,omitempty"`
	// InjectRelay (nexus setup only) turns on the gateway's mid-prompt injection relay (routing_inject.go).
	InjectRelay bool `json:"inject_relay,omitempty"`
	// AllowRestart (nexus setup only) lets injections reach restart-mode streams (an Ollama model behind the proxy is
	// cancelled and re-prompted, labelled). Off by default (plan 5b.2).
	AllowRestart bool `json:"allow_restart,omitempty"`
}

// RoutingRule is one picker rule: the first rule whose conditions all hold picks its combo.
type RoutingRule struct {
	HasTools        *bool  `json:"has_tools,omitempty"`
	MinPromptTokens int    `json:"min_prompt_tokens,omitempty"`
	MaxPromptTokens int    `json:"max_prompt_tokens,omitempty"`
	Combo           string `json:"combo"`
}

// RoutingPicker decides which combo "combo:auto" uses.
type RoutingPicker struct {
	// Mode: "rules" (default), "nexus-first" (NexusCombo first, then the rules' answer) or "decision" (the local
	// decision model, rules under the confidence line).
	Mode       string        `json:"mode,omitempty"`
	Default    string        `json:"default"`
	NexusCombo string        `json:"nexus_combo,omitempty"`
	Rules      []RoutingRule `json:"rules,omitempty"`
}

// RoutingDecider is the M10 local decision model (routing_decider.go).
type RoutingDecider struct {
	// URL is a loopback Ollama-compatible endpoint (http://127.0.0.1:11434 by default).
	URL string `json:"url,omitempty"`
	// Models are tried in order; the first one installed on that endpoint answers (choice O8: pjev-2b first, optional
	// sizes only if the owner installed them). None installed = rules.
	Models []string `json:"models"`
	// Confidence is the line under which the rules decide instead (default 0.9).
	Confidence float64 `json:"confidence,omitempty"`
	// TimeoutMS bounds one decision (default 3000).
	TimeoutMS int `json:"timeout_ms,omitempty"`
}

// RoutingSetup is the whole file.
type RoutingSetup struct {
	Version int             `json:"version"`
	Picker  RoutingPicker   `json:"picker"`
	Ollama  RoutingPool     `json:"ollama"`
	Nexus   RoutingPool     `json:"nexus"`
	Decider *RoutingDecider `json:"decider,omitempty"`
}

// comboRef is a resolved combo with the pool it belongs to.
type comboRef struct {
	pool  string // poolOllama | poolNexus
	combo *RoutingCombo
}

// find returns the combo named name, in either pool.
func (s *RoutingSetup) find(name string) (comboRef, bool) {
	for i := range s.Ollama.Combos {
		if s.Ollama.Combos[i].Name == name {
			return comboRef{poolOllama, &s.Ollama.Combos[i]}, true
		}
	}
	for i := range s.Nexus.Combos {
		if s.Nexus.Combos[i].Name == name {
			return comboRef{poolNexus, &s.Nexus.Combos[i]}, true
		}
	}
	return comboRef{}, false
}

// all lists every combo of both pools, Ollama first.
func (s *RoutingSetup) all() []comboRef {
	out := make([]comboRef, 0, len(s.Ollama.Combos)+len(s.Nexus.Combos))
	for i := range s.Ollama.Combos {
		out = append(out, comboRef{poolOllama, &s.Ollama.Combos[i]})
	}
	for i := range s.Nexus.Combos {
		out = append(out, comboRef{poolNexus, &s.Nexus.Combos[i]})
	}
	return out
}

// loopbackURL reports whether raw is an http(s) URL on a loopback host with no credentials, query or fragment.
//
// Security: keeps the decision model's prompts on the owner's computer (CWE-200) and stops the setup from pointing
// the gateway at another host (CWE-918). Names other than "localhost" are not resolved: only literal loopback IPs.
func loopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Path != "" && u.Path != "/" {
		return false
	}
	h := u.Hostname()
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// validate checks the whole setup and fills defaults. It returns the first problem as a fixed text that never echoes
// the setup's own strings (CWE-209, CWE-117).
func (s *RoutingSetup) validate() error {
	if s.Version != routingSetupVersion {
		return errors.New("version must be 1")
	}
	seen := map[string]bool{}
	checkPool := func(label string, p *RoutingPool, nexus bool) error {
		if len(p.Combos) > routingMaxCombos {
			return fmt.Errorf("%s: at most %d combos", label, routingMaxCombos)
		}
		for i := range p.Combos {
			c := &p.Combos[i]
			if !routingNameRe.MatchString(c.Name) || c.Name == routingAutoCombo {
				return fmt.Errorf("%s: combo %d: name must match ^[a-z0-9][a-z0-9-]{0,31}$ and not be auto", label, i+1)
			}
			if seen[c.Name] {
				return fmt.Errorf("%s: combo %d: name is used twice (names are shared by both setups)", label, i+1)
			}
			seen[c.Name] = true
			if len(c.Description) > routingMaxDescChars || hasCtl(c.Description) {
				return fmt.Errorf("%s: combo %d: description is too long or has control characters", label, i+1)
			}
			if len(c.Models) == 0 || len(c.Models) > routingMaxModels {
				return fmt.Errorf("%s: combo %d: 1 to %d models", label, i+1, routingMaxModels)
			}
			for _, m := range c.Models {
				if !routingModelRe.MatchString(m) || strings.HasPrefix(m, routingComboPrefix) || strings.Contains(m, "..") {
					return fmt.Errorf("%s: combo %d: a model name is not valid (combos cannot name combos)", label, i+1)
				}
			}
			tseen := map[string]bool{}
			for _, t := range c.Tiers {
				if (t != routeTierOwn && t != routeTierSlot && t != routeTierStandby) || tseen[t] {
					return fmt.Errorf("%s: combo %d: tiers are own, slot and standby, each at most once", label, i+1)
				}
				tseen[t] = true
			}
			if len(c.Tiers) == 0 {
				c.Tiers = []string{routeTierOwn, routeTierSlot, routeTierStandby}
			}
			if c.MaxRequestsPerMinute < 0 || c.MaxRequestsPerMinute > routingMaxReqPerMin {
				return fmt.Errorf("%s: combo %d: max_requests_per_minute is 0 to %d", label, i+1, routingMaxReqPerMin)
			}
			if c.MaxTokensPerHour < 0 || c.MaxTokensPerHour > routingMaxTokPerHour {
				return fmt.Errorf("%s: combo %d: max_tokens_per_hour is out of range", label, i+1)
			}
			if c.RTKMaxToolChars == 0 {
				c.RTKMaxToolChars = routingRTKDefault
			}
			if c.RTKMaxToolChars < routingRTKMinChars || c.RTKMaxToolChars > routingRTKMaxChars {
				return fmt.Errorf("%s: combo %d: rtk_max_tool_chars is %d to %d", label, i+1, routingRTKMinChars, routingRTKMaxChars)
			}
		}
		if !nexus && (len(p.PassFields) > 0 || p.InjectRelay || p.AllowRestart) {
			return errors.New("ollama: pass_fields, inject_relay and allow_restart belong to the nexus setup only")
		}
		fseen := map[string]bool{}
		for _, f := range p.PassFields {
			if !routingNexusFields[f] || fseen[f] {
				return errors.New("nexus: pass_fields may only list nexus_inject, once")
			}
			fseen[f] = true
		}
		return nil
	}
	if err := checkPool("ollama", &s.Ollama, false); err != nil {
		return err
	}
	if err := checkPool("nexus", &s.Nexus, true); err != nil {
		return err
	}
	if s.Nexus.InjectRelay && !fieldListed(s.Nexus.PassFields, "nexus_inject") {
		return errors.New("nexus: inject_relay needs nexus_inject in pass_fields")
	}
	p := &s.Picker
	switch p.Mode {
	case "":
		p.Mode = "rules"
	case "rules", "nexus-first", "decision":
	default:
		return errors.New("picker: mode must be rules, nexus-first or decision")
	}
	total := len(s.Ollama.Combos) + len(s.Nexus.Combos)
	if total > 0 {
		if _, ok := s.find(p.Default); !ok {
			return errors.New("picker: default must name a combo of either setup")
		}
	} else if p.Default != "" {
		return errors.New("picker: default names a combo but no combos exist")
	}
	if p.Mode == "nexus-first" {
		if r, ok := s.find(p.NexusCombo); !ok || r.pool != poolNexus {
			return errors.New("picker: nexus-first needs nexus_combo to name a combo of the nexus setup")
		}
	} else if p.NexusCombo != "" {
		return errors.New("picker: nexus_combo is only used with mode nexus-first")
	}
	if len(p.Rules) > routingMaxRules {
		return fmt.Errorf("picker: at most %d rules", routingMaxRules)
	}
	for i, r := range p.Rules {
		if _, ok := s.find(r.Combo); !ok {
			return fmt.Errorf("picker: rule %d names no combo", i+1)
		}
		if r.MinPromptTokens < 0 || r.MaxPromptTokens < 0 || (r.MaxPromptTokens > 0 && r.MaxPromptTokens < r.MinPromptTokens) {
			return fmt.Errorf("picker: rule %d has a bad token range", i+1)
		}
	}
	if p.Mode == "decision" && s.Decider == nil {
		return errors.New("picker: mode decision needs a decider block")
	}
	if d := s.Decider; d != nil {
		if d.URL == "" {
			d.URL = "http://127.0.0.1:11434"
		}
		if !loopbackURL(d.URL) {
			// SECURITY: prompts sent to the decision model never leave this computer (CWE-200, CWE-918).
			return errors.New("decider: url must be http(s) on a loopback address (127.0.0.1, ::1 or localhost), no path")
		}
		if len(d.Models) == 0 || len(d.Models) > routingMaxDeciders {
			return fmt.Errorf("decider: 1 to %d models", routingMaxDeciders)
		}
		for _, m := range d.Models {
			if !routingModelRe.MatchString(m) || strings.Contains(m, "..") {
				return errors.New("decider: a model name is not valid")
			}
		}
		if d.Confidence == 0 {
			d.Confidence = 0.9
		}
		if d.Confidence < routingDeciderMinConf || d.Confidence > 1 {
			return errors.New("decider: confidence is 0.5 to 1")
		}
		if d.TimeoutMS == 0 {
			d.TimeoutMS = 3000
		}
		if d.TimeoutMS < 100 || d.TimeoutMS > routingDeciderMaxMS {
			return errors.New("decider: timeout_ms is 100 to 30000")
		}
	}
	return nil
}

func fieldListed(list []string, f string) bool {
	for _, x := range list {
		if x == f {
			return true
		}
	}
	return false
}

// decodeRoutingSetup parses and validates a setup document with a closed shape.
func decodeRoutingSetup(b []byte) (*RoutingSetup, error) {
	if len(b) > routingSetupMaxBytes {
		return nil, errors.New("the setup is larger than 64 KiB")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields() // SECURITY: closed shape (CWE-20)
	var s RoutingSetup
	if err := dec.Decode(&s); err != nil {
		return nil, errors.New("the setup is not valid JSON of the routing setup shape")
	}
	if dec.More() {
		return nil, errors.New("the setup has trailing data")
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// routingStore holds the live setup and its budgets.
type routingStore struct {
	path   string
	setup  atomic.Pointer[RoutingSetup]
	digest atomic.Value // string
	wmu    sync.Mutex   // serializes writes of the file and swaps
	budget *comboBudgets
	dec    atomic.Pointer[deciderClient]
}

// loadRoutingStore reads path (missing file = empty setup). A file that exists but does not parse is an error.
func loadRoutingStore(path string) (*routingStore, error) {
	s := &routingStore{path: path, budget: newComboBudgets()}
	empty := &RoutingSetup{Version: routingSetupVersion}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.swap(empty, nil)
		return s, nil
	case err != nil:
		return nil, errors.New("GATEWAY_ROUTING_SETUP_FILE could not be read")
	}
	setup, derr := decodeRoutingSetup(b)
	if derr != nil {
		return nil, fmt.Errorf("GATEWAY_ROUTING_SETUP_FILE: %v", derr)
	}
	s.swap(setup, b)
	return s, nil
}

// swap installs a new setup and resets the decision model client.
func (s *routingStore) swap(setup *RoutingSetup, raw []byte) {
	if raw == nil {
		raw, _ = json.Marshal(setup)
	}
	h := sha256.Sum256(raw)
	s.setup.Store(setup)
	s.digest.Store(hex.EncodeToString(h[:]))
	if setup.Decider != nil {
		s.dec.Store(newDeciderClient(*setup.Decider))
	} else {
		s.dec.Store(nil)
	}
	s.budget.reset()
}

// current returns the live setup (never nil once loaded).
func (s *routingStore) current() *RoutingSetup { return s.setup.Load() }

// decider returns the live decision model client or nil.
func (s *routingStore) decider() *deciderClient { return s.dec.Load() }

// routingStoreOf returns the gateway's routing store, or nil when GATEWAY_ROUTING_SETUP_FILE is unset.
func (g *Gateway) routingStoreOf() *routingStore { return g.routing }

// readSetupBody reads an admin body capped at routingSetupMaxBytes.
func readSetupBody(w http.ResponseWriter, r *http.Request) ([]byte, *apiErr) {
	r.Body = http.MaxBytesReader(w, r.Body, routingSetupMaxBytes)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return nil, newErr(413, "request too large", "too_large")
		}
		return nil, newErr(400, "unreadable body", "invalid_request")
	}
	return b, nil
}

// handleRoutingSetup serves the setup routes. adminGuard checked the key before dispatch.
func (g *Gateway) handleRoutingSetup(w http.ResponseWriter, r *http.Request) *apiErr {
	s := g.routingStoreOf()
	if s == nil {
		return newErr(404, "no routing setup on this gateway (set GATEWAY_ROUTING_SETUP_FILE)", "not_found")
	}
	sub := strings.TrimPrefix(r.URL.Path, routingSetupRoute)
	switch {
	case sub == "" && r.Method == http.MethodGet:
		out := Map{"setup": s.current(), "sha256": s.digest.Load(), "budgets": s.budget.status()}
		if d := s.decider(); d != nil {
			out["decider_status"] = d.status(r.Context())
		}
		send(w, 200, out, nil)
		return nil
	case sub == "/check" && r.Method == http.MethodPost:
		b, e := readSetupBody(w, r)
		if e != nil {
			return e
		}
		if _, err := decodeRoutingSetup(b); err != nil {
			send(w, 200, Map{"valid": false, "problem": err.Error()}, nil)
			return nil
		}
		send(w, 200, Map{"valid": true}, nil)
		return nil
	case sub == "" && r.Method == http.MethodPut:
		b, e := readSetupBody(w, r)
		if e != nil {
			return e
		}
		setup, err := decodeRoutingSetup(b)
		if err != nil {
			return newErr(400, err.Error(), "invalid_setup")
		}
		s.wmu.Lock()
		// SECURITY: owner-only atomic write (CWE-732, CWE-367); the live setup changes only after the file is safe.
		werr := writeFileAtomic(s.path, b)
		if werr == nil {
			s.swap(setup, b)
		}
		s.wmu.Unlock()
		if werr != nil {
			return newErr(500, "the routing setup could not be saved", "server_error")
		}
		send(w, 200, Map{"saved": true, "sha256": s.digest.Load(), "saved_at": time.Now().UTC().Format(time.RFC3339)}, nil)
		return nil
	}
	return newErr(405, "method not allowed", "method_not_allowed")
}
