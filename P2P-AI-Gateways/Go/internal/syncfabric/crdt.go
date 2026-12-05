package syncfabric

// crdt.go — state-based CRDTs: a last-writer-wins register and an observed-remove set. Both merges are commutative,
// associative and idempotent (a join semilattice), which is what makes replicas converge whatever the order or
// duplication of the states they exchange.

import "sort"

// Caps on untrusted state (CWE-400, CWE-770).
const (
	MaxElements    = 4096 // elements in one OR-Set
	MaxTagsPerElem = 64   // add-tags kept per element (older tags fold away on removal)
	MaxValueLen    = 8192 // bytes in one register value
	MaxTombstones  = 65536
)

// LWW is a last-writer-wins register of a string value.
type LWW struct {
	Value string    `json:"v"`
	At    Timestamp `json:"t"`
}

// Set writes v at ts if ts is later than the current write. Returns whether it changed the register.
func (r *LWW) Set(v string, ts Timestamp) bool {
	if len(v) > MaxValueLen || !ts.After(r.At) {
		return false
	}
	r.Value, r.At = v, ts
	return true
}

// Merge folds another replica's register in (keeps the later write; equal timestamps are the same write).
func (r *LWW) Merge(o LWW) { r.Set(o.Value, o.At) }

// ORSet is an observed-remove set of strings ("add wins" over a concurrent remove). Each add carries a unique tag;
// a remove tombstones only the tags it observed.
type ORSet struct {
	Adds       map[string]map[string]bool `json:"adds"`       // element -> live add tags
	Tombstones map[string]bool            `json:"tombstones"` // removed tags
}

// NewORSet returns an empty set.
func NewORSet() *ORSet {
	return &ORSet{Adds: map[string]map[string]bool{}, Tombstones: map[string]bool{}}
}

// Add inserts elem with a fresh unique tag (for example the writer id plus an HLC reading). Returns false when a cap
// would be exceeded.
func (s *ORSet) Add(elem, tag string) bool {
	if s.Tombstones[tag] {
		return false // a tag is never reused after removal
	}
	tags := s.Adds[elem]
	if tags == nil {
		if len(s.Adds) >= MaxElements {
			return false
		}
		tags = map[string]bool{}
		s.Adds[elem] = tags
	}
	if len(tags) >= MaxTagsPerElem {
		return false
	}
	tags[tag] = true
	return true
}

// Remove deletes elem by tombstoning every tag this replica has observed for it.
func (s *ORSet) Remove(elem string) {
	for tag := range s.Adds[elem] {
		if len(s.Tombstones) < MaxTombstones {
			s.Tombstones[tag] = true
		}
	}
	delete(s.Adds, elem)
}

// Contains reports whether elem has a live tag.
func (s *ORSet) Contains(elem string) bool { return len(s.Adds[elem]) > 0 }

// Elements lists the live elements, sorted.
func (s *ORSet) Elements() []string {
	out := make([]string, 0, len(s.Adds))
	for e, tags := range s.Adds {
		if len(tags) > 0 {
			out = append(out, e)
		}
	}
	sort.Strings(out)
	return out
}

// Merge folds another replica's state in: union of tombstones, union of add tags minus tombstones.
func (s *ORSet) Merge(o *ORSet) {
	for tag := range o.Tombstones {
		if len(s.Tombstones) >= MaxTombstones {
			break
		}
		s.Tombstones[tag] = true
	}
	for elem, tags := range o.Adds {
		for tag := range tags {
			s.Add(elem, tag)
		}
	}
	for elem, tags := range s.Adds {
		for tag := range tags {
			if s.Tombstones[tag] {
				delete(tags, tag)
			}
		}
		if len(tags) == 0 {
			delete(s.Adds, elem)
		}
	}
}
