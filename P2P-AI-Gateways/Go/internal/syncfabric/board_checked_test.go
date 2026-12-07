package syncfabric

// board_checked_test.go — NR-11 step 2 edges: closed decoding, checked merges (hostile ids, tags, values and
// far-future stamps are skipped), canonical digests, envelope opening, and brainstorm/07 experiment 2: two writers
// editing offline converge through encode, decode and MergeChecked in both directions.

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	mrand "math/rand"
	"strings"
	"testing"
)

func TestDecodeBoardClosedAndCapped(t *testing.T) {
	if _, err := DecodeBoard([]byte(`{"tasks":{"adds":{},"tombstones":{}},"fields":{},"extra":1}`)); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := DecodeBoard([]byte(`{"tasks":null,"fields":{"t":{"f":{"v":"x","t":{"w":1,"l":0,"n":"a","z":1}}}}}`)); err == nil {
		t.Fatal("unknown nested field accepted")
	}
	if _, err := DecodeBoard(make([]byte, MaxBoardBytes+1)); err != ErrBoardTooLarge {
		t.Fatal("oversized board decoded")
	}
	b, err := DecodeBoard([]byte(`{}`))
	if err != nil || b.Tasks == nil || b.Tasks.Adds == nil || b.Fields == nil {
		t.Fatalf("empty board not normalised: %v", err)
	}
	if b.Digest() != NewBoard().Digest() {
		t.Fatal("an empty decoded board must digest like a new one")
	}
}

func TestMergeCheckedSkipsHostileEntries(t *testing.T) {
	const now = 1_800_000_000_000
	ts := func(w int64, n string) Timestamp { return Timestamp{Wall: w, Node: n} }
	o := NewBoard()
	o.Tasks.Adds["good"] = map[string]bool{"a@1": true}
	o.Tasks.Adds["../etc"] = map[string]bool{"a@2": true}                      // bad id
	o.Tasks.Adds["long-tag"] = map[string]bool{strings.Repeat("x", 161): true} // tag over the cap
	o.Tasks.Adds["dead"] = map[string]bool{"a@3": false}                       // a false entry is not a live tag
	o.Fields["good"] = map[string]*LWW{
		"title":  {Value: "ok", At: ts(now, "a")},
		"future": {Value: "pinned", At: ts(now+10*60_000, "a")}, // ahead of the limit
		"bad id": {Value: "x", At: ts(now, "a")},
		"huge":   {Value: strings.Repeat("v", MaxValueLen+1), At: ts(now, "a")},
		"nonode": {Value: "x", At: ts(now, "")},
	}
	b := NewBoard()
	skipped := b.MergeChecked(o, now+60_000)
	if skipped != 7 {
		t.Fatalf("skipped %d, want 7", skipped)
	}
	if got := b.Tasks.Elements(); len(got) != 1 || got[0] != "good" || b.Get("good", "title") != "ok" ||
		b.Get("good", "future") != "" {
		t.Fatalf("merged state: %v %v", got, b.Snapshot())
	}
}

func TestOpenChecksSignatureAndShape(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	e := &Envelope{Writer: "m1", Seq: 7, Topic: "board/roadmap", Payload: []byte(`{}`)}
	if err := Seal(e, priv); err != nil {
		t.Fatal(err)
	}
	if err := Open(e, pub); err != nil {
		t.Fatalf("valid envelope refused: %v", err)
	}
	if Open(e, otherPub) == nil {
		t.Fatal("wrong key accepted")
	}
	for name, mutate := range map[string]func(c *Envelope){
		"payload": func(c *Envelope) { c.Payload = []byte(`{"x":1}`) },
		"topic":   func(c *Envelope) { c.Topic = "board/other" },
		"seq":     func(c *Envelope) { c.Seq = 8 },
		"writer":  func(c *Envelope) { c.Writer = "m2" },
	} {
		c := *e
		mutate(&c)
		if Open(&c, pub) == nil {
			t.Errorf("tampered %s accepted", name)
		}
	}
	if Open(&Envelope{Writer: "m1", Topic: "t"}, pub) != ErrBadEnvelope {
		t.Fatal("zero sequence accepted")
	}
}

// TestTwoWritersConvergeOverTheWire is brainstorm/07 experiment 2: two replicas apply 1,000 random operations
// offline (adds, removes, field writes, claims), then exchange encoded states in both orders.
func TestTwoWritersConvergeOverTheWire(t *testing.T) {
	for seed := int64(1); seed <= 20; seed++ {
		r := mrand.New(mrand.NewSource(seed))
		wall := int64(1_800_000_000_000)
		clocks := []*Clock{}
		for _, n := range []string{"w-a", "w-b"} {
			c, _ := NewClock(n, func() int64 { wall += int64(r.Intn(3)); return wall }, 60_000)
			clocks = append(clocks, c)
		}
		reps := []*Board{NewBoard(), NewBoard()}
		for op := 0; op < 1000; op++ {
			i := r.Intn(2)
			b, c := reps[i], clocks[i]
			id := fmt.Sprintf("t%d", r.Intn(40))
			switch r.Intn(4) {
			case 0:
				ts := c.Now()
				b.AddTask(id, fmt.Sprintf("%s@%d.%d", ts.Node, ts.Wall, ts.Logical))
			case 1:
				b.RemoveTask(id)
			case 2:
				b.Set(id, "status", fmt.Sprintf("s%d", r.Intn(5)), c.Now())
			default:
				b.Claim(id, ts0(c), c.Now())
			}
			if r.Intn(50) == 0 { // an occasional exchange in the middle, as a gossip round would do
				exchange(t, reps[0], reps[1], wall+60_000)
			}
		}
		exchange(t, reps[0], reps[1], wall+60_000)
		if reps[0].Digest() != reps[1].Digest() || reps[0].Digest() == "" {
			t.Fatalf("seed %d: replicas differ after the exchange", seed)
		}
		// Idempotent: exchanging again changes nothing.
		d := reps[0].Digest()
		exchange(t, reps[0], reps[1], wall+60_000)
		if reps[0].Digest() != d {
			t.Fatalf("seed %d: a repeated exchange changed the state", seed)
		}
	}
}

// ts0 is the claiming writer's id.
func ts0(c *Clock) string { return c.node }

// exchange sends a's encoding to b and b's (after the merge) back to a, as the hub round trip does.
func exchange(t *testing.T, a, b *Board, maxWall int64) {
	t.Helper()
	raw, err := a.Encode()
	if err != nil {
		t.Fatal(err)
	}
	in, err := DecodeBoard(raw)
	if err != nil {
		t.Fatal(err)
	}
	if n := b.MergeChecked(in, maxWall); n != 0 {
		t.Fatalf("an honest board had %d entries skipped", n)
	}
	raw, _ = b.Encode()
	back, _ := DecodeBoard(raw)
	a.MergeChecked(back, maxWall)
}
