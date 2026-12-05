package syncfabric

// hlc.go — hybrid logical clocks (Kulkarni et al., 2014). A timestamp is (wall ms, logical counter, node id). It
// stays close to wall time, which helps people, and still orders causally related events: if B saw A, then
// HLC(B) > HLC(A), even with clock skew between machines.

import (
	"errors"
	"sync"
)

// MaxNodeIDLen bounds node ids carried in timestamps (CWE-400).
const MaxNodeIDLen = 64

// Timestamp is one HLC reading. The zero value is "never".
type Timestamp struct {
	Wall    int64  `json:"w"` // milliseconds since the Unix epoch
	Logical uint32 `json:"l"` // counter for events in the same millisecond
	Node    string `json:"n"` // writer id: the final tie-breaker, so the order is total
}

// Compare returns -1, 0 or 1: a total order by (Wall, Logical, Node).
func (a Timestamp) Compare(b Timestamp) int {
	switch {
	case a.Wall != b.Wall:
		return cmp64(a.Wall, b.Wall)
	case a.Logical != b.Logical:
		return cmp64(int64(a.Logical), int64(b.Logical))
	case a.Node < b.Node:
		return -1
	case a.Node > b.Node:
		return 1
	}
	return 0
}

// After reports whether a is strictly later than b.
func (a Timestamp) After(b Timestamp) bool { return a.Compare(b) > 0 }

func cmp64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// ErrClockSkew is returned when a remote timestamp is further in the future than the allowed drift.
var ErrClockSkew = errors.New("syncfabric: remote timestamp is too far in the future")

// ErrBadNode is returned for an empty or over-long node id.
var ErrBadNode = errors.New("syncfabric: node id must be 1..64 bytes")

// Clock is a thread-safe HLC for one node.
type Clock struct {
	mu       sync.Mutex
	node     string
	now      func() int64 // wall clock in ms (injected for tests)
	maxDrift int64        // ms a remote reading may be ahead of our wall clock
	last     Timestamp
}

// NewClock returns a clock for node. now gives wall milliseconds; maxDriftMs bounds accepted remote skew
// (for example 60000).
func NewClock(node string, now func() int64, maxDriftMs int64) (*Clock, error) {
	if node == "" || len(node) > MaxNodeIDLen {
		return nil, ErrBadNode
	}
	return &Clock{node: node, now: now, maxDrift: maxDriftMs}, nil
}

// Now returns a fresh timestamp for a local event, strictly after every earlier one from this clock.
func (c *Clock) Now() Timestamp {
	c.mu.Lock()
	defer c.mu.Unlock()
	pt := c.now()
	if pt > c.last.Wall {
		c.last = Timestamp{Wall: pt, Node: c.node}
	} else {
		c.last = Timestamp{Wall: c.last.Wall, Logical: c.last.Logical + 1, Node: c.node}
	}
	return c.last
}

// Observe folds a remote timestamp into the clock (on receiving a message) and returns a timestamp for the receive
// event. SECURITY: a remote wall time more than maxDrift ahead of ours is refused (ErrClockSkew) and not folded in.
func (c *Clock) Observe(remote Timestamp) (Timestamp, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	pt := c.now()
	if remote.Wall > pt+c.maxDrift {
		return Timestamp{}, ErrClockSkew
	}
	wall := max(pt, c.last.Wall, remote.Wall)
	var logical uint32
	switch {
	case wall == c.last.Wall && wall == remote.Wall:
		logical = max(c.last.Logical, remote.Logical) + 1
	case wall == c.last.Wall:
		logical = c.last.Logical + 1
	case wall == remote.Wall:
		logical = remote.Logical + 1
	}
	c.last = Timestamp{Wall: wall, Logical: logical, Node: c.node}
	return c.last, nil
}
