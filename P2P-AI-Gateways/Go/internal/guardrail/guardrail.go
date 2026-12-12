// Package guardrail is the P2P-AI port of nexus-engine's defensive agent guardrail
// (crates/nexus-proxy/src/mcp_nx/guardrail.rs, docs/features/agent-guardrail.md, nexus-engine 64b253b4).
// It decides, for one action an agent proposes, whether it may run, and keeps a hash-chained audit trail.
//
// SYNC: this file is copied byte for byte to P2P-AI-Nodes/Go/internal/guardrail/guardrail.go (the node is a
// separate Go module); TestNodeCopyIsIdentical in the node module fails when the two differ. Change both together,
// and keep the decision order, reason codes and audit bytes equal to the Rust original (shared vectors in
// guardrail_test.go).
//
// Inputs / trust boundaries: every Action field comes from a model and is untrusted until Check returns Allow.
// The Profile (scope, argv rules, budgets, approval level) is operator-owned configuration.
//
// Decision order (all fail closed), identical to the Rust GuardedRun::check:
//  1. turn ceiling: every action is a turn, refused ones included (bounded probing, NIST SC-5);
//  2. scope / argv / tool id: deny-by-default authorization, before any accounting (NIST AC-3);
//  3. per-target token bucket, network only;
//  4. token ceiling (estimate = ceil(bytes/4));
//  5. side-effect budget (Write or Destructive);
//  6. approval threshold (NeedsApproval is NOT an allow).
//
// Security controls: CWE-918 (hosts on an allow-list, IP literals never match), CWE-22 (paths normalized
// lexically, must sit under an absolute root), CWE-78 (exec: exact token argv-prefix, no shell), CWE-20 / CWE-117
// (tool ids from a strict alphabet), CWE-400 / CWE-770 (budgets, bucket and audit caps), CWE-345 / NIST AU-9,
// AU-10 (audit entries chain SHA-256 hashes), CWE-209 / CWE-532 (reason codes are fixed strings, never arguments).
// Dependencies: Go standard library only (crypto/sha256, encoding/hex, net/netip, sort, strconv, strings).
package guardrail

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"sort"
	"strconv"
	"strings"
)

// Hard caps, equal to the Rust original (CWE-770).
const (
	MaxRules   = 4096
	MaxTargets = 65536
	MaxAudit   = 1048576
)

// Level is the server-owned side-effect class of an action: Readonly < Write < Destructive.
// SECURITY: decided by the operator or tool registry, never by the model (OWASP LLM08).
type Level int

const (
	Readonly Level = iota
	Write
	Destructive
)

// String is the level's wire name.
func (l Level) String() string {
	switch l {
	case Write:
		return "write"
	case Destructive:
		return "destructive"
	default:
		return "readonly"
	}
}

// ParseLevel reads readonly, write or destructive.
func ParseLevel(s string) (Level, error) {
	switch s {
	case "readonly":
		return Readonly, nil
	case "write":
		return Write, nil
	case "destructive":
		return Destructive, nil
	}
	return Readonly, errors.New("level must be readonly, write or destructive")
}

// Kind names an action kind.
type Kind string

const (
	KindTool  Kind = "tool"
	KindExec  Kind = "exec"
	KindNet   Kind = "net"
	KindRead  Kind = "read"
	KindWrite Kind = "write"
)

// Action is one proposed action. Only the fields of its Kind are used.
type Action struct {
	Kind      Kind
	Tool      string   // KindTool: tool id, bare or server:tool
	ToolLevel Level    // KindTool: operator-owned level
	EstTokens int      // KindTool: caller's token estimate
	Argv      []string // KindExec: program first
	Host      string   // KindNet
	Port      uint16   // KindNet
	Path      string   // KindRead / KindWrite
}

func (a Action) level() Level {
	switch a.Kind {
	case KindTool:
		return a.ToolLevel
	case KindExec, KindWrite:
		return Write // the agent cannot claim readonly for these
	default:
		return Readonly
	}
}

func (a Action) estTokens() int {
	switch a.Kind {
	case KindTool:
		return a.EstTokens
	case KindExec:
		return EstimateTokens(strings.Join(a.Argv, " "))
	case KindNet:
		return EstimateTokens(a.Host)
	default:
		return EstimateTokens(a.Path)
	}
}

// canonical is the action's audit form: compact JSON with sorted keys, the bytes serde_json writes for the Rust
// json!() value (string escaping as serde_json: \" \\ \b \f \n \r \t, other controls as \u00xx, nothing else).
func (a Action) canonical() string {
	var b strings.Builder
	switch a.Kind {
	case KindTool:
		b.WriteString(`{"est":` + strconv.Itoa(a.EstTokens) + `,"k":"tool","level":"` + a.ToolLevel.String() + `","tool":`)
		writeJSONString(&b, a.Tool)
		b.WriteString("}")
	case KindExec:
		b.WriteString(`{"argv":[`)
		for i, s := range a.Argv {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSONString(&b, s)
		}
		b.WriteString(`],"k":"exec"}`)
	case KindNet:
		b.WriteString(`{"host":`)
		writeJSONString(&b, a.Host)
		b.WriteString(`,"k":"net","port":` + strconv.Itoa(int(a.Port)) + "}")
	default:
		b.WriteString(`{"k":"` + string(a.Kind) + `","path":`)
		writeJSONString(&b, a.Path)
		b.WriteString("}")
	}
	return b.String()
}

func writeJSONString(b *strings.Builder, s string) {
	const hexd = "0123456789abcdef"
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				b.WriteString(`\u00`)
				b.WriteByte(hexd[c>>4])
				b.WriteByte(hexd[c&0xf])
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
}

// Verdict is the outcome of one check. Code is the fixed reason code: allow, needs_approval, out_of_scope,
// argv_not_allowed, bad_tool_id, turn_budget, token_budget, side_effect_budget or target_rate.
type Verdict struct {
	Code  string
	Level string // for needs_approval: the level that triggered it
}

// Allowed is true only for allow (needs_approval is not a pass).
func (v Verdict) Allowed() bool { return v.Code == "allow" }

// Scope holds the reachable hosts and filesystem roots. The zero value allows nothing.
type Scope struct {
	hosts []string
	roots []string
}

// AllowHost adds an exact host or a *.suffix pattern (which also matches the bare suffix).
// SECURITY: IP literals and malformed names are refused (CWE-918).
func (s *Scope) AllowHost(pattern string) error {
	if len(s.hosts) >= MaxRules {
		return errors.New("too many host rules")
	}
	p := strings.ToLower(strings.TrimSpace(pattern))
	bare := strings.TrimPrefix(p, "*.")
	if bare == "" || len(bare) > 253 || isIP(bare) || !validHostname(bare) {
		return errors.New("bad host pattern")
	}
	for _, h := range s.hosts {
		if h == p {
			return nil
		}
	}
	s.hosts = append(s.hosts, p)
	return nil
}

// AllowRoot adds an absolute filesystem root.
func (s *Scope) AllowRoot(root string) error {
	if len(s.roots) >= MaxRules {
		return errors.New("too many path rules")
	}
	if !strings.HasPrefix(root, "/") {
		return errors.New("root must be absolute")
	}
	n := NormalizePath(root)
	for _, r := range s.roots {
		if r == n {
			return nil
		}
	}
	s.roots = append(s.roots, n)
	return nil
}

// HostInScope reports whether host is allow-listed. IP literals and malformed names never are.
func (s *Scope) HostInScope(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if isIP(h) || !validHostname(h) {
		return false
	}
	for _, d := range s.hosts {
		if suffix, ok := strings.CutPrefix(d, "*."); ok {
			if h == suffix || strings.HasSuffix(h, "."+suffix) {
				return true
			}
		} else if h == d {
			return true
		}
	}
	return false
}

// PathInScope reports whether the lexically normalized absolute path is a root or under one (CWE-22).
func (s *Scope) PathInScope(path string) bool {
	if !strings.HasPrefix(path, "/") {
		return false
	}
	n := NormalizePath(path)
	for _, r := range s.roots {
		if n == r || strings.HasPrefix(n, r+"/") {
			return true
		}
	}
	return false
}

// ArgvRules holds allowed exec argv-prefixes. The zero value allows no exec.
type ArgvRules struct{ prefixes [][]string }

// AllowPrefix adds an argv-prefix such as ["git","status"].
func (r *ArgvRules) AllowPrefix(prefix []string) error {
	if len(r.prefixes) >= MaxRules {
		return errors.New("too many argv rules")
	}
	if len(prefix) == 0 {
		return errors.New("empty argv prefix")
	}
	for _, p := range prefix {
		if p == "" {
			return errors.New("empty argv prefix")
		}
	}
	r.prefixes = append(r.prefixes, append([]string(nil), prefix...))
	return nil
}

// ArgvAllowed matches whole tokens only: no shell, no glob (CWE-78).
func (r *ArgvRules) ArgvAllowed(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
outer:
	for _, p := range r.prefixes {
		if len(argv) < len(p) {
			continue
		}
		for i := range p {
			if argv[i] != p[i] {
				continue outer
			}
		}
		return true
	}
	return false
}

// Budget is the whole-run ceilings. Zero in a field means no actions of that kind.
type Budget struct {
	MaxTurns       uint64
	MaxTokens      uint64
	MaxSideEffects uint64
}

// DefaultBudget is the Rust default: 100 turns, 1,000,000 tokens, 20 side effects.
func DefaultBudget() Budget { return Budget{MaxTurns: 100, MaxTokens: 1_000_000, MaxSideEffects: 20} }

// Noise is the per-host token bucket for network actions.
type Noise struct {
	Capacity     float64
	RefillPerSec float64
}

// DefaultNoise is the Rust default: burst 8, refill 1 per second.
func DefaultNoise() Noise { return Noise{Capacity: 8, RefillPerSec: 1} }

// Profile is the operator-owned policy of a run.
type Profile struct {
	Scope      Scope
	Argv       ArgvRules
	Budget     Budget
	Noise      Noise
	ApprovalAt Level
}

// LockedDown is the deny-almost-everything start: empty scope, no argv rules, default budgets and noise,
// approval for destructive actions (NIST AC-3).
func LockedDown() Profile {
	return Profile{Budget: DefaultBudget(), Noise: DefaultNoise(), ApprovalAt: Destructive}
}

// AuditEntry is one tamper-evident decision record.
type AuditEntry struct {
	Seq          uint64 `json:"seq"`
	AtMs         uint64 `json:"at_ms"`
	ActionSHA256 string `json:"action_sha256"`
	Verdict      string `json:"verdict"`
	ChainSHA256  string `json:"chain_sha256"`
}

type bucket struct {
	tokens float64
	lastMs uint64
}

// Run is a live guarded run. Not safe for concurrent use; callers serialize Check.
type Run struct {
	profile                    Profile
	turns, tokens, sideEffects uint64
	noise                      map[string]*bucket
	audit                      []AuditEntry
	lastChain                  string
}

// NewRun starts a run under profile.
func NewRun(p Profile) *Run { return &Run{profile: p, noise: map[string]*bucket{}} }

// Audit returns a copy of the trail.
func (r *Run) Audit() []AuditEntry { return append([]AuditEntry(nil), r.audit...) }

// Spent reports the turns, tokens and side effects used so far.
func (r *Run) Spent() (turns, tokens, sideEffects uint64) { return r.turns, r.tokens, r.sideEffects }

// ErrAuditFull is returned when the trail is at MaxAudit: fail closed rather than drop history (NIST AU-4).
var ErrAuditFull = errors.New("audit trail full")

// Check decides one action at nowMs and records it. Perform the action only when the verdict is Allowed;
// route needs_approval to the approval gate.
func (r *Run) Check(a Action, nowMs uint64) (Verdict, AuditEntry, error) {
	if len(r.audit) >= MaxAudit {
		return Verdict{}, AuditEntry{}, ErrAuditFull
	}
	v := r.decide(a, nowMs)
	sum := sha256.Sum256([]byte(a.canonical()))
	actionSHA := hex.EncodeToString(sum[:])
	seq := uint64(len(r.audit))
	e := AuditEntry{Seq: seq, AtMs: nowMs, ActionSHA256: actionSHA, Verdict: v.Code,
		ChainSHA256: chain(r.lastChain, seq, actionSHA, v.Code)}
	r.lastChain = e.ChainSHA256
	r.audit = append(r.audit, e)
	return v, e, nil
}

func chain(prev string, seq uint64, actionSHA, verdict string) string {
	s := sha256.Sum256([]byte(prev + "|" + strconv.FormatUint(seq, 10) + "|" + actionSHA + "|" + verdict))
	return hex.EncodeToString(s[:])
}

func (r *Run) decide(a Action, nowMs uint64) Verdict {
	p := &r.profile
	if r.turns >= p.Budget.MaxTurns {
		return Verdict{Code: "turn_budget"}
	}
	r.turns++
	switch a.Kind {
	case KindNet:
		if !p.Scope.HostInScope(a.Host) {
			return Verdict{Code: "out_of_scope"}
		}
	case KindRead, KindWrite:
		if !p.Scope.PathInScope(a.Path) {
			return Verdict{Code: "out_of_scope"}
		}
	case KindExec:
		if !p.Argv.ArgvAllowed(a.Argv) {
			return Verdict{Code: "argv_not_allowed"}
		}
	case KindTool:
		if !ValidToolID(a.Tool) {
			return Verdict{Code: "bad_tool_id"}
		}
	default:
		return Verdict{Code: "bad_tool_id"} // unknown kind: fail closed
	}
	if a.Kind == KindNet && !r.takeNoise(a.Host, nowMs) {
		return Verdict{Code: "target_rate"}
	}
	est := uint64(max(a.estTokens(), 0))
	if r.tokens+est > p.Budget.MaxTokens || r.tokens+est < r.tokens {
		return Verdict{Code: "token_budget"}
	}
	lvl := a.level()
	if lvl >= Write {
		if r.sideEffects >= p.Budget.MaxSideEffects {
			return Verdict{Code: "side_effect_budget"}
		}
		r.sideEffects++
	}
	r.tokens += est
	if lvl >= p.ApprovalAt {
		return Verdict{Code: "needs_approval", Level: lvl.String()}
	}
	return Verdict{Code: "allow"}
}

func (r *Run) takeNoise(host string, nowMs uint64) bool {
	cfg := r.profile.Noise
	k := strings.ToLower(host)
	b := r.noise[k]
	if b == nil {
		if len(r.noise) >= MaxTargets {
			return false
		}
		b = &bucket{tokens: cfg.Capacity, lastMs: nowMs}
		r.noise[k] = b
	}
	elapsed := float64(nowMs-min(nowMs, b.lastMs)) / 1000
	b.tokens = min(b.tokens+elapsed*cfg.RefillPerSec, cfg.Capacity)
	b.lastMs = max(b.lastMs, nowMs)
	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

// VerifyAudit recomputes the chain; false when any entry was edited, inserted or reordered (NIST AU-10).
func VerifyAudit(trail []AuditEntry) bool {
	prev := ""
	for i, e := range trail {
		if e.Seq != uint64(i) || chain(prev, e.Seq, e.ActionSHA256, e.Verdict) != e.ChainSHA256 {
			return false
		}
		prev = e.ChainSHA256
	}
	return true
}

// EstimateTokens is ceil(len(bytes)/4), as nexus-engine estimate_tokens.
func EstimateTokens(s string) int { return (len(s) + 3) / 4 }

// ValidIdent is 1-64 bytes of [A-Za-z0-9_.-], not starting with . or -.
func ValidIdent(s string) bool {
	if s == "" || len(s) > 64 || s[0] == '.' || s[0] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}

// ValidToolID is a ValidIdent or one server:tool pair of them.
func ValidToolID(s string) bool {
	if server, tool, ok := strings.Cut(s, ":"); ok {
		return ValidIdent(server) && ValidIdent(tool)
	}
	return ValidIdent(s)
}

func validHostname(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if l == "" || len(l) > 63 {
			return false
		}
		for i := 0; i < len(l); i++ {
			c := l[i]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func isIP(s string) bool {
	_, err := netip.ParseAddr(s)
	return err == nil
}

// NormalizePath collapses . and empty segments and resolves .. lexically; never rises above /.
func NormalizePath(p string) string {
	var out []string
	for _, seg := range strings.Split(p, "/") {
		switch seg {
		case "", ".":
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, seg)
		}
	}
	if len(out) == 0 {
		return "/"
	}
	return "/" + strings.Join(out, "/")
}

// sortedCodes lists every reason code (for docs and tests).
func sortedCodes() []string {
	c := []string{"allow", "needs_approval", "out_of_scope", "argv_not_allowed", "bad_tool_id", "turn_budget",
		"token_budget", "side_effect_budget", "target_rate"}
	sort.Strings(c)
	return c
}
