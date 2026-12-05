package syncfabric

// board.go — a task board CRDT (brainstorm/07 L3 and TN-3): task membership is an OR-Set, every task field (title,
// status, notes, assignee, ...) is a last-writer-wins register. A claim is "set assignee": two simultaneous claims
// resolve to the later (Wall, Logical, Node) on every replica, so the loser sees it lost within one exchange.
// Board text is untrusted data when it reaches a model prompt (OWASP LLM01); callers must frame it as notes.

import (
	"regexp"
	"sort"
)

// MaxFieldsPerTask bounds fields per task (CWE-400).
const MaxFieldsPerTask = 32

// idRe is the allow-list for task ids and field names (CWE-20).
var idRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Board is one replica of a board.
type Board struct {
	Tasks  *ORSet                     `json:"tasks"`
	Fields map[string]map[string]*LWW `json:"fields"` // task id -> field -> register
}

// NewBoard returns an empty board.
func NewBoard() *Board { return &Board{Tasks: NewORSet(), Fields: map[string]map[string]*LWW{}} }

// AddTask adds task id with a unique tag (use the writer id and an HLC reading). False on a bad id or a cap.
func (b *Board) AddTask(id, tag string) bool { return idRe.MatchString(id) && b.Tasks.Add(id, tag) }

// RemoveTask removes the task (its fields stay as history until the task is re-added).
func (b *Board) RemoveTask(id string) { b.Tasks.Remove(id) }

// Set writes field of task id at ts. False on a bad name, a cap, or an older write.
func (b *Board) Set(id, field, value string, ts Timestamp) bool {
	if !idRe.MatchString(id) || !idRe.MatchString(field) {
		return false
	}
	fs := b.Fields[id]
	if fs == nil {
		fs = map[string]*LWW{}
		b.Fields[id] = fs
	}
	r := fs[field]
	if r == nil {
		if len(fs) >= MaxFieldsPerTask {
			return false
		}
		r = &LWW{}
		fs[field] = r
	}
	return r.Set(value, ts)
}

// Claim sets the task's assignee to who at ts (the "lock" of brainstorm/07 TN-3).
func (b *Board) Claim(id, who string, ts Timestamp) bool { return b.Set(id, "assignee", who, ts) }

// Get returns the field's value ("" when unset).
func (b *Board) Get(id, field string) string {
	if r := b.Fields[id][field]; r != nil {
		return r.Value
	}
	return ""
}

// Merge folds another replica in. Fields of unknown tasks are kept (a remove and a concurrent edit both survive;
// re-adding the task shows the edit), which keeps the merge a semilattice join.
func (b *Board) Merge(o *Board) {
	b.Tasks.Merge(o.Tasks)
	for id, fs := range o.Fields {
		if !idRe.MatchString(id) {
			continue
		}
		for field, r := range fs {
			if r != nil {
				b.Set(id, field, r.Value, r.At)
			}
		}
	}
}

// Snapshot is a deterministic view of the live tasks and their fields, for comparing replicas and for display.
func (b *Board) Snapshot() []map[string]string {
	out := []map[string]string{}
	for _, id := range b.Tasks.Elements() {
		row := map[string]string{"id": id}
		names := make([]string, 0, len(b.Fields[id]))
		for f := range b.Fields[id] {
			names = append(names, f)
		}
		sort.Strings(names)
		for _, f := range names {
			row[f] = b.Fields[id][f].Value
		}
		out = append(out, row)
	}
	return out
}
