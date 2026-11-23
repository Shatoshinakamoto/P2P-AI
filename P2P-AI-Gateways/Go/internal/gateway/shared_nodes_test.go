package gateway

// shared_nodes_test.go -- gateway replicas phase 1 (shared_nodes.go): node approvals and the node signing key shared
// by two replicas through one Redis (miniredis, in-process).
//
// Security coverage (docs/features/gateway-replicas.md, section 7): approve on B, route on A within one sync
// interval; revoke on B, A stops routing and dispatching; the approvals file is imported once and no longer written;
// a tampered shared record is never applied and stops a new replica from starting (CWE-20, CWE-345, CWE-636); a
// Redis outage keeps the last copy only for approvalMaxStale, then nobody is approved (fail closed); a replica with
// another signing key refuses to start (NIST SP 800-57); the shared table is capped (CWE-770).

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// testClock is a settable clock for the approval store.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func sharedClient(t *testing.T, mr *miniredis.Miniredis) *SharedState {
	t.Helper()
	c := redis.NewClient(&redis.Options{Addr: mr.Addr(), ReadTimeout: sharedOpTimeout, WriteTimeout: sharedOpTimeout, MaxRetries: -1})
	t.Cleanup(func() { _ = c.Close() })
	return newSharedStateFromClient(c, "test")
}

// attachReplica starts one replica with node attachment and approval on, the given key and approvals files, and
// returns it with the error of UseSharedState (nil: it joined the deployment).
func attachReplica(t *testing.T, mr *miniredis.Miniredis, keyFile, approvalsFile string, clock *testClock) (*attachEnv, error) {
	t.Helper()
	ae := setupAttach(t, func(c *Config) {
		c.NodeKeyFile = keyFile
		c.NodeRequireApproval, c.NodeApprovalsFile = true, approvalsFile
	})
	ae.gw.attach.approvals.now = clock.now
	return ae, ae.gw.UseSharedState(sharedClient(t, mr))
}

func TestSharedNodeApprovalsAcrossReplicas(t *testing.T) {
	mr := miniredis.RunT(t)
	dir := t.TempDir()
	key := filepath.Join(dir, "node.key")
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}

	// A has an approvals file with one approval from its single-replica days: it is imported.
	old := nodeApproval{PeerID: strings.Repeat("b", 40), MaxVRAMGB: 1, MaxRAMGB: 2, MaxCPUCores: 3, ApprovedAt: 1, ApprovedBy: "k1", Trust: "trusted"}
	file := filepath.Join(dir, "approvals.json")
	raw, _ := json.Marshal(approvalsFile{Approvals: []nodeApproval{old}})
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := attachReplica(t, mr, key, file, clock)
	if err != nil {
		t.Fatal(err)
	}
	b, err := attachReplica(t, mr, key, "", clock)
	if err != nil {
		t.Fatalf("a replica with the same key must join: %v", err)
	}
	if got, ok := b.gw.attach.approvals.get(old.PeerID); !ok || got.Trust != "trusted" || got.MaxCPUCores != 3 {
		t.Fatalf("the file's approval did not reach B: %+v %v", got, ok)
	}

	// A node attaches to A. Approved on B: B knows at once, A within one sync interval.
	f := newFakeNode(t, a)
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	if n := attachedNodes(a.gw); len(n) != 0 {
		t.Fatalf("unapproved node routed: %+v", n)
	}
	r := b.call("POST", "/v1/admin/nodes/approve", adminKey, Map{"peer_id": f.peer, "max_vram_gb": 4, "max_ram_gb": 8, "max_cpu_cores": 2})
	eq(t, r.status, 200, r.text)
	if _, ok := b.gw.attach.approvals.get(f.peer); !ok {
		t.Fatal("B does not see its own approval")
	}
	f.sendCaps(0, 8, 2)
	if n := attachedNodes(a.gw); len(n) != 0 {
		t.Fatal("A routed before its next check (the test clock did not move)")
	}
	clock.add(approvalSyncInterval)
	f.sendCaps(0, 8, 2)
	n := attachedNodes(a.gw)
	if len(n) != 1 || n[0].RAMGB != 8 || n[0].CPUCores != 2 {
		t.Fatalf("approval from B not applied on A: %+v", n)
	}
	k := a.userKey(-1)
	eq(t, a.call("POST", "/api/chat", k, chat("hi", Map{"stream": false})).status, 200, "chat on A through the node approved on B")

	// The file is no longer written in shared mode: Redis is the source.
	if after, _ := os.ReadFile(file); string(after) != string(raw) {
		t.Fatalf("the approvals file was written in shared mode: %s", after)
	}

	// Revoked on B: A refuses dispatch and unroutes after one interval.
	eq(t, b.call("DELETE", "/v1/admin/nodes/approved/"+f.peer, adminKey, nil).status, 200, "revoke on B")
	clock.add(approvalSyncInterval)
	if a.gw.attach.approved(f.peer) {
		t.Fatal("A still counts the revoked node as approved")
	}
	if r := a.call("POST", "/api/chat", k, chat("hi", Map{"stream": false})); r.status < 400 {
		t.Fatalf("chat on A after the revoke on B = %d", r.status)
	}
	f.sendCaps(0, 8, 2)
	if n := attachedNodes(a.gw); len(n) != 0 {
		t.Fatalf("revoked node still routed on A: %+v", n)
	}
	// Both admin lists agree.
	for name, e := range map[string]*attachEnv{"A": a, "B": b} {
		list := e.call("GET", "/v1/admin/nodes/attached", adminKey, nil)
		if apprs := list.json["approvals"].([]any); len(apprs) != 1 || apprs[0].(Map)["peer_id"] != old.PeerID {
			t.Fatalf("%s lists %v", name, list.json["approvals"])
		}
	}

	// A tampered record (an unknown trust level) is never applied: A keeps its last good copy.
	mr.HSet("test:nodeappr", strings.Repeat("c", 40), `{"peer_id":"`+strings.Repeat("c", 40)+`","max_vram_gb":1,"max_ram_gb":1,"max_cpu_cores":1,"trust":"root"}`)
	if _, err := mr.Incr("test:nodeappr:ver", 1); err != nil {
		t.Fatal(err)
	}
	clock.add(approvalSyncInterval)
	if _, ok := a.gw.attach.approvals.get(strings.Repeat("c", 40)); ok {
		t.Fatal("a tampered approval was applied")
	}
	if _, ok := a.gw.attach.approvals.get(old.PeerID); !ok {
		t.Fatal("the last good copy was dropped at once")
	}
	// ...and a new replica that cannot load the shared table does not start.
	if _, err := attachReplica(t, mr, key, "", clock); err == nil || !strings.Contains(err.Error(), "invalid record") {
		t.Fatalf("a replica started on a tampered shared table: %v", err)
	}
	mr.HDel("test:nodeappr", strings.Repeat("c", 40))

	// Redis down: the last copy for approvalMaxStale, then nobody is approved (fail closed).
	mr.Close()
	clock.add(approvalSyncInterval)
	if _, ok := a.gw.attach.approvals.get(old.PeerID); !ok {
		t.Fatal("a short Redis outage dropped the approvals at once")
	}
	clock.add(approvalMaxStale)
	if _, ok := a.gw.attach.approvals.get(old.PeerID); ok {
		t.Fatal("approvals still used after approvalMaxStale without Redis")
	}
	if r := b.call("POST", "/v1/admin/nodes/approve", adminKey, Map{"peer_id": f.peer, "max_vram_gb": 1, "max_ram_gb": 1, "max_cpu_cores": 1}); r.status != 503 {
		t.Fatalf("approve without Redis = %d %s, want 503", r.status, r.text)
	}
}

func TestSharedNodeKeyMustMatch(t *testing.T) {
	mr := miniredis.RunT(t)
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	a, err := attachReplica(t, mr, filepath.Join(t.TempDir(), "a.key"), "", clock)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := mr.Get("test:nodekey"); got != a.gw.NodePublicKeyHex() {
		t.Fatalf("the public key in Redis is %q", got)
	}
	// SECURITY: only the public key is in Redis, never the seed.
	seed, _ := os.ReadFile(a.gw.Cfg.NodeKeyFile)
	for _, k := range mr.Keys() {
		if v, err := mr.Get(k); err == nil && strings.Contains(v, strings.TrimSpace(string(seed))) {
			t.Fatalf("the private seed is in Redis under %s", k)
		}
	}
	if _, err := attachReplica(t, mr, filepath.Join(t.TempDir(), "other.key"), "", clock); !errors.Is(err, errNodeKeyMismatch) {
		t.Fatalf("a replica with another signing key joined: %v", err)
	}
	// An API-only replica (no node listener) signs nothing and joins without a key.
	e := setup(t, nil)
	if err := e.gw.UseSharedState(sharedClient(t, mr)); err != nil {
		t.Fatalf("API-only replica: %v", err)
	}
	// A planned key change: the operator deletes the record once, then the new key is recorded.
	mr.Del("test:nodekey")
	if _, err := attachReplica(t, mr, filepath.Join(t.TempDir(), "new.key"), "", clock); err != nil {
		t.Fatalf("after the record was deleted: %v", err)
	}
	if err := sharedClient(t, mr).ClaimNodeKey("not-hex"); err == nil {
		t.Fatal("a malformed public key was accepted")
	}
}

func TestSharedApprovalsTableIsCapped(t *testing.T) {
	mr := miniredis.RunT(t)
	s := sharedClient(t, mr)
	for i := 0; i < maxNodeApprovals; i++ {
		mr.HSet("test:nodeappr", hex40(i), "x")
	}
	a := nodeApproval{PeerID: strings.Repeat("d", 40), MaxVRAMGB: 1, MaxRAMGB: 1, MaxCPUCores: 1}
	if _, err := s.PutApproval(a); !errors.Is(err, errApprovalsFull) {
		t.Fatalf("a full table took a new approval: %v", err)
	}
	if n, err := s.ImportApprovals([]nodeApproval{a}); err != nil || n != 0 {
		t.Fatalf("import into a full table: %d %v", n, err)
	}
	// Replacing an existing entry is allowed when full.
	mr.HDel("test:nodeappr", hex40(0))
	if _, err := s.PutApproval(a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutApproval(a); err != nil {
		t.Fatalf("replacing an approval in a full table: %v", err)
	}
	if found, _, err := s.DeleteApproval(strings.Repeat("e", 40)); err != nil || found {
		t.Fatalf("delete of a missing approval: %v %v", found, err)
	}
}

// hex40 is a distinct 40-hex peer id for i.
func hex40(i int) string {
	const digits = "0123456789abcdef"
	b := []byte(strings.Repeat("0", 40))
	for p := 39; i > 0; p-- {
		b[p] = digits[i%16]
		i /= 16
	}
	return string(b)
}

// The approval scripts and the signing-key check on a real Redis (single, Sentinel or Cluster; P2P_TEST_REDIS_URL),
// where Lua runs in Redis itself rather than in miniredis' interpreter.
func TestSharedApprovalsRealRedis(t *testing.T) {
	s, _ := realRedis(t)
	a := nodeApproval{PeerID: strings.Repeat("a", 40), MaxVRAMGB: 8, MaxRAMGB: 16, MaxCPUCores: 4, ApprovedAt: 1, ApprovedBy: "k", Trust: "public"}
	if v, err := s.ApprovalsVersion(); err != nil || v != 0 {
		t.Fatalf("fresh version: %d %v", v, err)
	}
	if n, err := s.ImportApprovals([]nodeApproval{a}); err != nil || n != 1 {
		t.Fatalf("import: %d %v", n, err)
	}
	if n, err := s.ImportApprovals([]nodeApproval{a}); err != nil || n != 0 {
		t.Fatalf("second import must add nothing: %d %v", n, err)
	}
	b := a
	b.PeerID = strings.Repeat("b", 40)
	if v, err := s.PutApproval(b); err != nil || v != 2 {
		t.Fatalf("put: %d %v", v, err)
	}
	m, ver, err := s.LoadApprovals()
	if err != nil || ver != 2 || len(m) != 2 || m[b.PeerID].Trust != "public" {
		t.Fatalf("load: %v %d %v", m, ver, err)
	}
	if found, v, err := s.DeleteApproval(a.PeerID); err != nil || !found || v != 3 {
		t.Fatalf("delete: %v %d %v", found, v, err)
	}
	pub := strings.Repeat("ab", 32)
	if err := s.ClaimNodeKey(pub); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimNodeKey(pub); err != nil {
		t.Fatalf("the same key again: %v", err)
	}
	if err := s.ClaimNodeKey(strings.Repeat("cd", 32)); !errors.Is(err, errNodeKeyMismatch) {
		t.Fatalf("another key: %v", err)
	}
}
