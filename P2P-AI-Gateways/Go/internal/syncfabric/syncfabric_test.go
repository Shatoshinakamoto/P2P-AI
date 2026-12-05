package syncfabric

// syncfabric_test.go — HLC ordering and skew refusal; CRDT laws (commutative, associative, idempotent) by a seeded
// fuzz of 1,000 operations over three replicas merged in random orders with duplicates (brainstorm/07 experiment 2);
// Merkle diff exactness; envelope signature, tamper, replay, membership and size checks.

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	mrand "math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestHLCMonotonicAndCausal(t *testing.T) {
	wall := int64(1000)
	a, _ := NewClock("a", func() int64 { return wall }, 60000)
	b, _ := NewClock("b", func() int64 { return wall - 500 }, 60000) // b's clock is 500 ms behind
	t1 := a.Now()
	t2 := a.Now()
	if !t2.After(t1) {
		t.Fatal("same-ms events must still increase")
	}
	recv, err := b.Observe(t2)
	if err != nil || !recv.After(t2) {
		t.Fatalf("receive must be after send despite skew: %v %v", recv, err)
	}
	if next := b.Now(); !next.After(recv) {
		t.Fatal("clock went backwards after observe")
	}
	if _, err := b.Observe(Timestamp{Wall: wall + 10_000_000, Node: "evil"}); err != ErrClockSkew {
		t.Fatalf("far-future timestamp accepted: %v", err)
	}
	if next := b.Now(); next.Wall > wall+60000 {
		t.Fatal("refused timestamp moved the clock")
	}
	if _, err := NewClock("", nil, 0); err != ErrBadNode {
		t.Fatal("empty node id accepted")
	}
	if _, err := NewClock(strings.Repeat("x", 65), nil, 0); err != ErrBadNode {
		t.Fatal("long node id accepted")
	}
}

func boardJSON(t *testing.T, b *Board) string {
	t.Helper()
	j, err := json.Marshal(b.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	return string(j)
}

func cloneBoard(t *testing.T, b *Board) *Board {
	t.Helper()
	j, _ := json.Marshal(b)
	var c Board
	if err := json.Unmarshal(j, &c); err != nil {
		t.Fatal(err)
	}
	if c.Tasks.Adds == nil {
		c.Tasks.Adds = map[string]map[string]bool{}
	}
	if c.Tasks.Tombstones == nil {
		c.Tasks.Tombstones = map[string]bool{}
	}
	if c.Fields == nil {
		c.Fields = map[string]map[string]*LWW{}
	}
	return &c
}

func TestBoardConvergesUnderAnyMergeOrder(t *testing.T) {
	for seed := int64(1); seed <= 10; seed++ {
		rng := mrand.New(mrand.NewSource(seed))
		wall := int64(0)
		clocks := make([]*Clock, 3)
		reps := make([]*Board, 3)
		for i := range reps {
			clocks[i], _ = NewClock(fmt.Sprintf("r%d", i), func() int64 { return wall }, 1<<40)
			reps[i] = NewBoard()
		}
		var snapshots []*Board
		for op := 0; op < 1000; op++ {
			wall += int64(rng.Intn(3))
			i := rng.Intn(3)
			r, c := reps[i], clocks[i]
			task := fmt.Sprintf("t%d", rng.Intn(12))
			switch rng.Intn(6) {
			case 0, 1:
				ts := c.Now()
				r.AddTask(task, fmt.Sprintf("%s@%d.%d", ts.Node, ts.Wall, ts.Logical))
			case 2:
				r.RemoveTask(task)
			case 3:
				r.Set(task, "status", []string{"todo", "doing", "done"}[rng.Intn(3)], c.Now())
			case 4:
				r.Claim(task, c.node, c.Now())
			case 5: // gossip: merge a random replica into this one, and observe its clock
				j := rng.Intn(3)
				r.Merge(cloneBoard(t, reps[j]))
				_, _ = c.Observe(clocks[j].last)
			}
			if op%97 == 0 {
				snapshots = append(snapshots, cloneBoard(t, r))
			}
		}
		// Final anti-entropy in three different random orders, with duplicates and stale snapshots mixed in: every
		// order must give the same state.
		var results []string
		for trial := 0; trial < 3; trial++ {
			all := []*Board{}
			for _, r := range reps {
				all = append(all, cloneBoard(t, r), cloneBoard(t, r))
			}
			for _, s := range snapshots {
				all = append(all, cloneBoard(t, s))
			}
			rng.Shuffle(len(all), func(a, b int) { all[a], all[b] = all[b], all[a] })
			acc := NewBoard()
			for _, b := range all {
				acc.Merge(b)
			}
			results = append(results, boardJSON(t, acc))
		}
		if results[0] != results[1] || results[1] != results[2] {
			t.Fatalf("seed %d: merge order changed the result", seed)
		}
		// Idempotence: merging a state into itself changes nothing.
		r := cloneBoard(t, reps[0])
		before := boardJSON(t, r)
		r.Merge(cloneBoard(t, r))
		if boardJSON(t, r) != before {
			t.Fatalf("seed %d: merge is not idempotent", seed)
		}
	}
}

func TestClaimRaceResolvesTheSameEverywhere(t *testing.T) {
	a, b := NewBoard(), NewBoard()
	ta := Timestamp{Wall: 100, Node: "alice"}
	tb := Timestamp{Wall: 100, Node: "bob"} // same instant: node id breaks the tie
	a.AddTask("t1", "alice@1")
	a.Claim("t1", "alice", ta)
	b.Merge(cloneBoard(t, a))
	b.Claim("t1", "bob", tb)
	a.Merge(cloneBoard(t, b))
	b.Merge(cloneBoard(t, a))
	if a.Get("t1", "assignee") != "bob" || b.Get("t1", "assignee") != "bob" {
		t.Fatalf("claim race: a=%s b=%s", a.Get("t1", "assignee"), b.Get("t1", "assignee"))
	}
}

func TestORSetAddWinsAndCaps(t *testing.T) {
	a := NewORSet()
	a.Add("x", "a1")
	b := NewORSet()
	b.Merge(a)
	b.Remove("x")    // b removes the add it saw
	a.Add("x", "a2") // concurrently a adds again
	a.Merge(b)
	b.Merge(a)
	if !a.Contains("x") || !b.Contains("x") {
		t.Fatal("concurrent add must win over a remove that did not observe it")
	}
	if a.Add("y", "a1") {
		t.Fatal("a tombstoned tag must not be reused")
	}
	s := NewORSet()
	for i := 0; i < MaxElements+10; i++ {
		s.Add(fmt.Sprintf("e%d", i), fmt.Sprintf("t%d", i))
	}
	if len(s.Elements()) != MaxElements {
		t.Fatalf("element cap not enforced: %d", len(s.Elements()))
	}
	bd := NewBoard()
	if bd.AddTask("bad id with spaces", "t") || bd.AddTask("x\nInjected", "t") || bd.Set("t", "f\x00", "v", Timestamp{Wall: 1}) {
		t.Fatal("bad ids accepted")
	}
	if bd.Set("t", "f", strings.Repeat("v", MaxValueLen+1), Timestamp{Wall: 1}) {
		t.Fatal("over-long value accepted")
	}
}

func TestMerkleDiffFindsExactlyTheChangedBuckets(t *testing.T) {
	a := map[string][32]byte{}
	for i := 0; i < 5000; i++ {
		a[fmt.Sprintf("node-%d", i)] = sha256.Sum256([]byte(fmt.Sprint(i)))
	}
	b := map[string][32]byte{}
	for k, v := range a {
		b[k] = v
	}
	if d := DigestOf(a).Diff(DigestOf(b)); d != nil {
		t.Fatalf("equal maps differ: %v", d)
	}
	changed := map[int]bool{}
	for i := 0; i < 50; i++ { // 1 % of entries differ
		k := fmt.Sprintf("node-%d", i*97)
		b[k] = sha256.Sum256([]byte("changed" + k))
		changed[BucketOf(k)] = true
	}
	b["brand-new"] = sha256.Sum256([]byte("x"))
	changed[BucketOf("brand-new")] = true
	diff := DigestOf(a).Diff(DigestOf(b))
	got := map[int]bool{}
	for _, x := range diff {
		got[x] = true
	}
	if !reflect.DeepEqual(got, changed) {
		t.Fatalf("diff buckets %v, want %v", got, changed)
	}
}

func TestEnvelopeSignReplayMembership(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	opub, opriv, _ := ed25519.GenerateKey(rand.Reader)
	_ = opub
	v := NewVerifier(map[string]ed25519.PublicKey{"gw-a": pub})
	e := &Envelope{Writer: "gw-a", Seq: 1, Topic: "board/demo", Payload: []byte(`{"x":1}`)}
	if err := Seal(e, priv); err != nil {
		t.Fatal(err)
	}
	if err := v.Accept(e); err != nil {
		t.Fatalf("valid envelope refused: %v", err)
	}
	if err := v.Accept(e); err != ErrReplay {
		t.Fatalf("replay accepted: %v", err)
	}
	e2 := &Envelope{Writer: "gw-a", Seq: 2, Topic: "board/demo", Payload: []byte(`{"x":2}`)}
	_ = Seal(e2, priv)
	e2.Payload = []byte(`{"x":3}`) // tampered after signing
	if err := v.Accept(e2); err != ErrBadSignature {
		t.Fatalf("tampered payload accepted: %v", err)
	}
	e3 := &Envelope{Writer: "gw-a", Seq: 3, Topic: "board/other", Payload: []byte(`{}`)}
	_ = Seal(e3, priv)
	e3.Topic = "board/demo" // topic swapped after signing
	if err := v.Accept(e3); err != ErrBadSignature {
		t.Fatalf("topic swap accepted: %v", err)
	}
	e4 := &Envelope{Writer: "gw-a", Seq: 4, Topic: "t", Payload: []byte(`{}`)}
	_ = Seal(e4, opriv) // right writer name, wrong key
	if err := v.Accept(e4); err != ErrBadSignature {
		t.Fatalf("wrong key accepted: %v", err)
	}
	e5 := &Envelope{Writer: "stranger", Seq: 1, Topic: "t", Payload: []byte(`{}`)}
	_ = Seal(e5, opriv)
	if err := v.Accept(e5); err != ErrUnknownWriter {
		t.Fatalf("non-member accepted: %v", err)
	}
	big := &Envelope{Writer: "gw-a", Seq: 9, Topic: "t", Payload: make([]byte, MaxPayload+1)}
	if Seal(big, priv) != ErrTooLarge || v.Accept(big) != ErrTooLarge {
		t.Fatal("oversized payload not refused")
	}
	if v.Accept(&Envelope{Writer: "gw-a", Seq: 0}) != ErrBadEnvelope || v.Accept(nil) != ErrBadEnvelope {
		t.Fatal("malformed envelope not refused")
	}
}
