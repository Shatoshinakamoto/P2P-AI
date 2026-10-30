// core.go: rate limiting, keys, metering, compression, registry, validation, signing.
// Controls: CWE-770 (buckets/caps), CWE-307 (lockout), CWE-918 (SSRF), CWE-208 (constant-time), NIST SC-5, IA-5.
package gateway

import (
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Clock returns seconds (monotonic-ish); injectable for tests.
type Clock func() float64

var start = time.Now()

// MonoClock is the default clock.
func MonoClock() float64 { return time.Since(start).Seconds() }

// Map is a JSON object.
type Map = map[string]any

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // CSPRNG failure is unrecoverable
	}
	return hex.EncodeToString(b)
}

func sha256Hex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// SafeEqual compares secrets in constant time (hashing equalises length).
func SafeEqual(a, b string) bool {
	ha, hb := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

// EstimateTokens is ceil(len/4).
func EstimateTokens(s string) int { return (len(s) + 3) / 4 }

// MonthKey is the UTC YYYY-MM period.
func MonthKey() string { return time.Now().UTC().Format("2006-01") }

// ---- token bucket / limiter

// TokenBucket is a classic refilling bucket.
type TokenBucket struct {
	rate, burst, tokens, last float64
	clock                     Clock
}

func NewBucket(rate, burst float64, clock Clock) *TokenBucket {
	return &TokenBucket{rate: rate, burst: burst, tokens: burst, last: clock(), clock: clock}
}

// Allow takes one token; returns retry-after seconds when denied.
func (b *TokenBucket) Allow() (bool, float64) {
	now := b.clock()
	b.tokens = math.Min(b.burst, b.tokens+(now-b.last)*b.rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	if b.rate > 0 {
		return false, (1 - b.tokens) / b.rate
	}
	return false, 3600
}

// RateLimiter holds keyed buckets with bounded memory (CWE-400).
type RateLimiter struct {
	mu          sync.Mutex
	rate, burst float64
	clock       Clock
	maxKeys     int
	buckets     map[string]*TokenBucket
}

func NewRateLimiter(rate, burst float64, clock Clock, maxKeys int) *RateLimiter {
	return &RateLimiter{rate: rate, burst: burst, clock: clock, maxKeys: maxKeys, buckets: map[string]*TokenBucket{}}
}

// Allow checks key; rate/burst <=0 mean defaults.
func (r *RateLimiter) Allow(key string, rate, burst float64) (bool, float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := r.buckets[key]
	if b == nil {
		if len(r.buckets) >= r.maxKeys {
			now := r.clock()
			for k, v := range r.buckets {
				if v.tokens+(now-v.last)*v.rate >= v.burst {
					delete(r.buckets, k)
				}
			}
			if len(r.buckets) >= r.maxKeys {
				r.buckets = map[string]*TokenBucket{}
			}
		}
		if rate <= 0 {
			rate, burst = r.rate, r.burst
		}
		b = NewBucket(rate, burst, r.clock)
		r.buckets[key] = b
	}
	return b.Allow()
}

// Size reports tracked keys.
func (r *RateLimiter) Size() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.buckets) }

// AuthFailTracker locks an IP out after repeated auth failures (CWE-307).
type AuthFailTracker struct {
	mu              sync.Mutex
	limit           int
	window, lockout float64
	clock           Clock
	fails           map[string][]float64
	locked          map[string]float64
}

func NewAuthFailTracker(limit int, window, lockout float64, clock Clock) *AuthFailTracker {
	return &AuthFailTracker{limit: limit, window: window, lockout: lockout, clock: clock, fails: map[string][]float64{}, locked: map[string]float64{}}
}

func (a *AuthFailTracker) LockedFor(ip string) float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	if u, ok := a.locked[ip]; ok {
		if u > now {
			return u - now
		}
		delete(a.locked, ip)
	}
	return 0
}

func (a *AuthFailTracker) Failure(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	if len(a.fails) > 50000 {
		a.fails = map[string][]float64{}
	}
	var keep []float64
	for _, t := range a.fails[ip] {
		if now-t < a.window {
			keep = append(keep, t)
		}
	}
	keep = append(keep, now)
	a.fails[ip] = keep
	if len(keep) >= a.limit {
		a.locked[ip] = now + a.lockout
		delete(a.fails, ip)
	}
}

func (a *AuthFailTracker) Success(ip string) { a.mu.Lock(); delete(a.fails, ip); a.mu.Unlock() }

// ---- keys & metering

type APIKey struct {
	ID, Name, Role, Hash string
	MonthlyCap           *int64
	RPS                  *float64
}

type Usage struct {
	Prompt   int64 `json:"prompt_tokens"`
	Compl    int64 `json:"completion_tokens"`
	Requests int64 `json:"requests"`
}

// KeyStore keeps only SHA-256 key hashes (CWE-256) and monthly usage.
type KeyStore struct {
	mu         sync.Mutex
	keys       map[string]*APIKey
	byHash     map[string]string
	usage      map[string]map[string]*Usage
	defaultCap int64
	stateFile  string
	dirty      bool
}

var nameRe = regexp.MustCompile(`^[\w .@-]{1,64}$`)

func NewKeyStore(adminKey string, defaultCap int64, stateFile string) *KeyStore {
	k := &KeyStore{keys: map[string]*APIKey{}, byHash: map[string]string{}, usage: map[string]map[string]*Usage{}, defaultCap: defaultCap, stateFile: stateFile}
	root := &APIKey{ID: "admin-root", Name: "root", Role: "admin", Hash: sha256Hex([]byte(adminKey))}
	k.keys[root.ID], k.byHash[root.Hash] = root, root.ID
	k.load()
	return k
}

// Create returns the key record and the secret (shown once).
func (k *KeyStore) Create(name, role string, cap *int64, rps *float64) (*APIKey, string, error) {
	if role == "" {
		role = "user"
	}
	if role != "user" && role != "admin" {
		return nil, "", errors.New("role must be user or admin")
	}
	if !nameRe.MatchString(name) {
		return nil, "", errors.New("invalid name")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", err
	}
	secret := "p2p-" + base64.RawURLEncoding.EncodeToString(raw)
	h := sha256Hex([]byte(secret))
	key := &APIKey{ID: "k" + h[:10], Name: name, Role: role, Hash: h, RPS: rps}
	if role == "user" {
		c := k.defaultCap
		if cap != nil {
			c = *cap
		}
		key.MonthlyCap = &c
	}
	k.mu.Lock()
	k.keys[key.ID], k.byHash[h] = key, key.ID
	k.dirty = true
	k.mu.Unlock()
	return key, secret, nil
}

func (k *KeyStore) Delete(id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	key := k.keys[id]
	if key == nil || id == "admin-root" {
		return false
	}
	delete(k.keys, id)
	delete(k.byHash, key.Hash)
	k.dirty = true
	return true
}

// Authenticate looks up by digest: no timing oracle on the secret.
func (k *KeyStore) Authenticate(token string) *APIKey {
	if token == "" {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if id, ok := k.byHash[sha256Hex([]byte(token))]; ok {
		return k.keys[id]
	}
	return nil
}

func (k *KeyStore) Record(id string, p, c int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.usage[id] == nil {
		k.usage[id] = map[string]*Usage{}
	}
	m := k.usage[id][MonthKey()]
	if m == nil {
		m = &Usage{}
		k.usage[id][MonthKey()] = m
	}
	m.Prompt += int64(p)
	m.Compl += int64(c)
	m.Requests++
	k.dirty = true
}

func (k *KeyStore) Used(id string) (p, c, req int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if m := k.usage[id][MonthKey()]; m != nil {
		return m.Prompt, m.Compl, m.Requests
	}
	return
}

func (k *KeyStore) Report(id string) Map {
	k.mu.Lock()
	key := k.keys[id]
	k.mu.Unlock()
	p, c, r := k.Used(id)
	out := Map{"key_id": id, "name": key.Name, "role": key.Role, "period": MonthKey(), "prompt_tokens": p,
		"completion_tokens": c, "total_tokens": p + c, "requests": r, "monthly_cap": nil, "remaining": nil}
	if key.Role != "admin" && key.MonthlyCap != nil {
		out["monthly_cap"] = *key.MonthlyCap
		rem := *key.MonthlyCap - (p + c)
		if rem < 0 {
			rem = 0
		}
		out["remaining"] = rem
	}
	return out
}

func (k *KeyStore) Public(key *APIKey) Map {
	m := Map{"id": key.ID, "name": key.Name, "role": key.Role, "monthly_cap": nil, "rps": nil}
	if key.MonthlyCap != nil {
		m["monthly_cap"] = *key.MonthlyCap
	}
	if key.RPS != nil {
		m["rps"] = *key.RPS
	}
	return m
}

func (k *KeyStore) List() []Map {
	k.mu.Lock()
	defer k.mu.Unlock()
	ids := make([]string, 0, len(k.keys))
	for id := range k.keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []Map{}
	for _, id := range ids {
		out = append(out, k.Public(k.keys[id]))
	}
	return out
}

func (k *KeyStore) IDs() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	ids := []string{}
	for id := range k.keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

type persisted struct {
	Keys  []*APIKey                    `json:"keys"`
	Usage map[string]map[string]*Usage `json:"usage"`
}

// Save writes hashes only, mode 0600, atomically.
func (k *KeyStore) Save() {
	if k.stateFile == "" {
		return
	}
	k.mu.Lock()
	if !k.dirty {
		k.mu.Unlock()
		return
	}
	k.dirty = false
	d := persisted{Usage: k.usage}
	for id, key := range k.keys {
		if id != "admin-root" {
			d.Keys = append(d.Keys, key)
		}
	}
	b, _ := json.Marshal(d)
	k.mu.Unlock()
	tmp := k.stateFile + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, k.stateFile)
	}
}

func (k *KeyStore) load() {
	if k.stateFile == "" {
		return
	}
	b, err := os.ReadFile(k.stateFile)
	if err != nil {
		return
	}
	var d persisted
	if json.Unmarshal(b, &d) != nil {
		return
	}
	for _, key := range d.Keys {
		k.keys[key.ID], k.byHash[key.Hash] = key, key.ID
	}
	if d.Usage != nil {
		k.usage = d.Usage
	}
}

// ---- compression

var (
	wsRe = regexp.MustCompile(`[ \t]+`)
	nlRe = regexp.MustCompile(`\n{3,}`)
)

func compressText(s string) string {
	return strings.TrimSpace(nlRe.ReplaceAllString(wsRe.ReplaceAllString(s, " "), "\n\n"))
}

func contentOf(m Map) string { s, _ := m["content"].(string); return s }

// CompressMessages collapses whitespace, drops duplicates and trims oldest non-system turns to the budget.
func CompressMessages(msgs []Map, budget int) []Map {
	out := []Map{}
	for _, orig := range msgs {
		m := Map{}
		for k, v := range orig {
			m[k] = v
		}
		if s, ok := m["content"].(string); ok {
			m["content"] = compressText(s)
		}
		if n := len(out); n > 0 && out[n-1]["role"] == m["role"] && contentOf(out[n-1]) == contentOf(m) && m["tool_calls"] == nil {
			continue
		}
		out = append(out, m)
	}
	total := 0
	for _, m := range out {
		total += EstimateTokens(contentOf(m))
	}
	drop := map[int]bool{}
	for i := 0; total > budget && i < len(out)-1; i++ {
		if out[i]["role"] != "system" {
			total -= EstimateTokens(contentOf(out[i]))
			drop[i] = true
		}
	}
	res := []Map{}
	for i, m := range out {
		if !drop[i] {
			res = append(res, m)
		}
	}
	return res
}

// GzipBody gzips only when worthwhile.
func GzipBody(data []byte, min int) ([]byte, bool) {
	if len(data) < min {
		return data, false
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, 5)
	zw.Write(data)
	zw.Close()
	if buf.Len() < len(data) {
		return buf.Bytes(), true
	}
	return data, false
}

// ---- validation

var toolName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func ValidateTools(tools any) string {
	if tools == nil {
		return ""
	}
	l, ok := tools.([]any)
	if !ok || len(l) > 128 {
		return "tools must be a list of at most 128 entries"
	}
	for _, t := range l {
		tm, ok := t.(Map)
		if !ok {
			return "invalid tool definition"
		}
		if ty, has := tm["type"]; has && ty != "function" {
			return "invalid tool definition"
		}
		fn, ok := tm["function"].(Map)
		nm, _ := fn["name"].(string)
		if !ok || !toolName.MatchString(nm) {
			return "invalid tool definition"
		}
		if b, _ := json.Marshal(t); len(b) > 32768 {
			return "tool definition too large"
		}
	}
	return ""
}

func ValidateMessages(msgs any) string {
	l, ok := msgs.([]any)
	if !ok || len(l) == 0 || len(l) > 4096 {
		return "messages must be a non-empty list"
	}
	for _, x := range l {
		m, ok := x.(Map)
		if !ok {
			return "invalid message role"
		}
		switch m["role"] {
		case "system", "user", "assistant", "tool":
		default:
			return "invalid message role"
		}
		if c, has := m["content"]; has && c != nil {
			if _, ok := c.(string); !ok {
				return "message content must be a string"
			}
		}
	}
	return ""
}

// FilterToolCalls drops model-emitted calls to functions the client did not declare.
func FilterToolCalls(calls any, tools []Map) []Map {
	allowed := map[string]bool{}
	for _, t := range tools {
		if fn, ok := t["function"].(Map); ok {
			if n, ok := fn["name"].(string); ok {
				allowed[n] = true
			}
		}
	}
	out := []Map{}
	l, _ := calls.([]any)
	for _, c := range l {
		cm, ok := c.(Map)
		if !ok {
			continue
		}
		fn, _ := cm["function"].(Map)
		if n, _ := fn["name"].(string); allowed[n] {
			out = append(out, cm)
		}
	}
	return out
}

var paramRe = regexp.MustCompile(`(\d+(?:\.\d+)?)b`)

func ModelVRAMGB(model string, over map[string]float64) float64 {
	if v, ok := over[model]; ok {
		return v
	}
	if strings.HasSuffix(model, "-cloud") || strings.Contains(model, ":cloud") {
		return 0
	}
	if m := paramRe.FindStringSubmatch(strings.ToLower(model)); m != nil {
		f, _ := strconv.ParseFloat(m[1], 64)
		return math.Round((f*0.6+1)*10) / 10
	}
	return 4
}

// CheckEndpoint is the SSRF guard for node endpoints (CWE-918).
func CheckEndpoint(raw string, allowPrivate bool) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "invalid endpoint"
	}
	host := u.Hostname()
	if (u.Scheme != "http" && u.Scheme != "https") || host == "" || u.User != nil {
		return "endpoint must be http(s) without credentials"
	}
	ip := net.ParseIP(host)
	if ip == nil {
		if host == "metadata.google.internal" {
			return "endpoint not allowed"
		}
		return ""
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return "endpoint address not allowed"
	}
	if !allowPrivate && (ip.IsPrivate() || ip.IsLoopback()) {
		return "private endpoints disabled"
	}
	return ""
}

// SignRequest returns the X-P2P-* headers; the MAC covers sha256 of the uncompressed body.
func SignRequest(key, body []byte, ts int64, nonce string) map[string]string {
	if ts == 0 {
		ts = time.Now().Unix()
	}
	if nonce == "" {
		nonce = randHex(16)
	}
	t := strconv.FormatInt(ts, 10)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(t + "." + nonce + "." + sha256Hex(body)))
	return map[string]string{"X-P2P-Gateway": "p2p-gateway", "X-P2P-Timestamp": t, "X-P2P-Nonce": nonce, "X-P2P-Signature": hex.EncodeToString(mac.Sum(nil))}
}

// ---- registry

type Node struct {
	ID, Name, Kind, Endpoint, TokenHash, Cluster string
	VRAMGB, RAMGB                                float64
	CPUCores                                     int
	Models                                       []string
	AcceptsGzip, IsStatic                        bool
	LastSeen                                     float64
	Inflight, Failures                           int
}

func (n *Node) CanServe(model string, need float64) bool {
	if len(n.Models) > 0 {
		found := false
		for _, m := range n.Models {
			if m == model || m == model+":latest" {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	cap := n.VRAMGB
	if n.Kind == "cpu" {
		cap = n.RAMGB * 0.8
	}
	return cap >= need
}

type Registry struct {
	mu       sync.Mutex
	Nodes    map[string]*Node
	Clusters []Cluster
	timeout  float64
	clock    Clock
}

func NewRegistry(cl []Cluster, timeout float64, clock Clock) *Registry {
	return &Registry{Nodes: map[string]*Node{}, Clusters: cl, timeout: timeout, clock: clock}
}

func (r *Registry) TierIndex() map[string]int {
	m := map[string]int{}
	for i, c := range r.Clusters {
		m[c.Name] = i
	}
	return m
}

func (r *Registry) assign(kind string, vram float64) string {
	if kind == "distributed" {
		return "distributed"
	}
	if kind == "cpu" {
		return r.Clusters[0].Name
	}
	best := r.Clusters[0].Name
	for _, c := range r.Clusters {
		if vram >= c.MinGB {
			best = c.Name
		}
	}
	return best
}

// Register adds/replaces a node by name and returns its secret token.
func (r *Registry) Register(n *Node) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	token := randHex(32)
	n.ID, n.TokenHash, n.LastSeen = randHex(8), sha256Hex([]byte(token)), r.clock()
	n.Cluster = r.assign(n.Kind, n.VRAMGB)
	for id, o := range r.Nodes {
		if o.Name == n.Name {
			delete(r.Nodes, id)
		}
	}
	r.Nodes[n.ID] = n
	return token
}

func (r *Registry) ByToken(token string) *Node {
	h := sha256Hex([]byte(token))
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range r.Nodes {
		if SafeEqual(n.TokenHash, h) {
			return n
		}
	}
	return nil
}

func (r *Registry) Remove(id string) { r.mu.Lock(); delete(r.Nodes, id); r.mu.Unlock() }

func (r *Registry) Heartbeat(n *Node, models []string) {
	r.mu.Lock()
	n.LastSeen, n.Failures = r.clock(), 0
	if models != nil {
		n.Models = models
	}
	r.mu.Unlock()
}

func (r *Registry) online(n *Node) bool { return n.IsStatic || r.clock()-n.LastSeen <= r.timeout }

func (r *Registry) Online(n *Node) bool { r.mu.Lock(); defer r.mu.Unlock(); return r.online(n) }

func (r *Registry) AddInflight(n *Node, d int) { r.mu.Lock(); n.Inflight += d; r.mu.Unlock() }
func (r *Registry) AddFailure(n *Node)         { r.mu.Lock(); n.Failures++; r.mu.Unlock() }

// Rebalance re-evaluates cluster membership and prunes long-dead nodes.
func (r *Registry) Rebalance() []Map {
	r.mu.Lock()
	defer r.mu.Unlock()
	moved := []Map{}
	for id, n := range r.Nodes {
		if c := r.assign(n.Kind, n.VRAMGB); c != n.Cluster {
			moved = append(moved, Map{"node": n.Name, "from": n.Cluster, "to": c})
			n.Cluster = c
		}
		if !n.IsStatic && r.clock()-n.LastSeen > r.timeout*10 {
			delete(r.Nodes, id)
		}
	}
	return moved
}

func (r *Registry) Candidates(model string, need float64) []*Node {
	r.mu.Lock()
	defer r.mu.Unlock()
	order := r.TierIndex()
	out := []*Node{}
	for _, n := range r.Nodes {
		if r.online(n) && n.Failures < 3 && n.Cluster != "distributed" && n.CanServe(model, need) {
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if order[out[i].Cluster] != order[out[j].Cluster] {
			return order[out[i].Cluster] < order[out[j].Cluster]
		}
		return out[i].Inflight < out[j].Inflight
	})
	return out
}

func (r *Registry) Distributed(model string) []*Node {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []*Node{}
	for _, n := range r.Nodes {
		ok := len(n.Models) == 0
		for _, m := range n.Models {
			ok = ok || m == model
		}
		if r.online(n) && n.Cluster == "distributed" && n.Failures < 3 && ok {
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Inflight < out[j].Inflight })
	return out
}

func (r *Registry) TiersStatus() []Map {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Map{}
	for i, c := range r.Clusters {
		total, on, vram := 0, 0, 0.0
		for _, n := range r.Nodes {
			if n.Cluster == c.Name {
				total++
				vram += n.VRAMGB
				if r.online(n) {
					on++
				}
			}
		}
		out = append(out, Map{"name": c.Name, "tier": i, "min_vram_gb": c.MinGB, "apex": i == len(r.Clusters)-1, "nodes_total": total, "nodes_online": on, "total_vram_gb": vram})
	}
	return out
}

func (r *Registry) DistributedStatus() Map {
	r.mu.Lock()
	defer r.mu.Unlock()
	total, on, vram := 0, 0, 0.0
	for _, n := range r.Nodes {
		if n.Cluster == "distributed" {
			total++
			vram += n.VRAMGB
			if r.online(n) {
				on++
			}
		}
	}
	return Map{"name": "distributed", "nodes_total": total, "nodes_online": on, "total_vram_gb": vram}
}
