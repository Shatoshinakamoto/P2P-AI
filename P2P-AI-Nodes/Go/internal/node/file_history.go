package node

// file_history.go - the file history of each project copy on this node (gap G2 of
// docs/restructure/desktop-visibility-and-redesign.md, NODE-SPEC section 9.2): every file a workspace tool created,
// changed, moved or deleted, every folder it made, every snapshot restore and every copy refresh from the gateway,
// with the time and, for text files up to 1 MiB, how many lines were added and removed. The volunteer's desktop app
// shows it as a git-style "Files and history" timeline. Read-only, through the loopback status server:
//
//	GET /changes                         the project copies that have a history: [{workspace, last_time, bytes}]
//	GET /changes?workspace=<id>&limit=N  that copy's changes, newest first (N 1 to 1000, default 200)
//
// Where it is kept: one owner-only JSON-lines file per copy, .hist-<workspace id>.jsonl directly under workspace_root,
// beside the copy's snapshot store, so it survives a node restart and is removed with the copy (drop, prune). Only
// project copies (prj-<32 hex>) get one: their whole life cycle is this node's, so no history outlives its copy.
//
// Inputs / trust boundaries: paths come from tool arguments a model wrote; they passed validToolPath (canonical,
// workspace-relative) before the call and are cut and cleaned again here (CWE-117). File contents are read only to
// count lines and are never stored or returned (CWE-200, NODE-SPEC 9.1 "metadata only"). The workspace query
// parameter is checked against the copy id pattern before any file is opened (CWE-22).
//
// SECURITY controls:
//   - Metadata only: kind, path, sizes, line counts, time, the tool's name; never contents, arguments or results
//     (CWE-200, CWE-532).
//   - No link is followed: the files counted are lstat'ed, opened, and checked to be the same file (CWE-59, CWE-367);
//     the history file is created 0600 under a root the node owns and only appended to or replaced by rename.
//   - Bounded: files over 1 MiB or with NUL bytes are not counted; a history over 1 MiB is cut to its newest half;
//     a read returns at most 1000 entries from at most 2 MiB (CWE-400).
//   - Recorded under the workspace's sync lock, which every tool call, copy and drop holds (CWE-362).
//   - Fail open for the history only: an error writing it is logged and never fails the tool call it describes.
//
// Dependencies: Go standard library only.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	histPrefix    = ".hist-"
	histSuffix    = ".jsonl"
	histTextMax   = 1 << 20 // largest file whose lines are counted
	histFileMax   = 1 << 20 // a history larger than this is cut to its newest half
	histReadMax   = 2 << 20 // most bytes read back for one answer
	histListMax   = 1000
	histListDef   = 200
	histPathChars = 512
)

// histMu serializes history file writes across workspaces (each workspace is also under its sync lock).
var histMu sync.Mutex

// FileChange is one entry of a copy's history.
type FileChange struct {
	Time    int64  `json:"time"`              // unix seconds
	Kind    string `json:"kind"`              // created | changed | deleted | moved | mkdir | restored | synced
	Path    string `json:"path,omitempty"`    // workspace-relative; for moved: the new path
	From    string `json:"from,omitempty"`    // moved: the old path
	Dir     bool   `json:"dir,omitempty"`     // the path is a folder
	Before  int64  `json:"bytes_before"`      // size before (0 when it did not exist)
	After   int64  `json:"bytes_after"`       // size after (0 when it is gone)
	Added   int    `json:"added"`             // lines added (when lines is true)
	Removed int    `json:"removed"`           // lines removed (when lines is true)
	Lines   bool   `json:"lines"`             // added and removed are known (text files up to 1 MiB)
	Files   int    `json:"files,omitempty"`   // restored: files put back or removed; synced: files in the copy
	Version int64  `json:"version,omitempty"` // synced: the project version the copy now holds
	Source  string `json:"source"`            // tool | sync
	Tool    string `json:"tool,omitempty"`    // source tool: the tool's name
}

// fileState is what a path held before or after a change. Text is kept only in memory, only to count lines.
type fileState struct {
	exists, dir, regular bool
	size                 int64
	text                 []byte
	textOK               bool
}

// histEnabled reports whether a workspace keeps a history: project copies only.
func histEnabled(wsID string) bool { return syncCopyIDRe.MatchString(wsID) }

// histFile is the history file of a copy.
func histFile(root, wsID string) string { return filepath.Join(root, histPrefix+wsID+histSuffix) }

// statePath reads what rel holds in workspace wsID. rel was checked by validToolPath.
func statePath(root, wsID, rel string) fileState {
	if rel == "" {
		return fileState{exists: true, dir: true}
	}
	p := filepath.Join(root, wsID, filepath.FromSlash(rel))
	st, err := os.Lstat(p)
	if err != nil {
		return fileState{}
	}
	s := fileState{exists: true, dir: st.IsDir(), regular: st.Mode().IsRegular(), size: st.Size()}
	if !s.regular || st.Size() > histTextMax {
		return s
	}
	f, err := os.Open(p)
	if err != nil {
		return s
	}
	defer f.Close()
	// SECURITY: the file opened must be the one lstat saw, so a link swapped in meanwhile is not read (CWE-367).
	if fst, err := f.Stat(); err != nil || !os.SameFile(st, fst) {
		return s
	}
	b, err := io.ReadAll(io.LimitReader(f, histTextMax+1))
	if err != nil || len(b) > histTextMax || bytes.IndexByte(b, 0) >= 0 {
		return s
	}
	s.text, s.textOK = b, true
	return s
}

// lineCounts returns the lines added and removed between a and b, counted as multisets of lines: equal to a
// line diff's counts when no line moved, and never more than the lines of each side.
func lineCounts(a, b []byte) (added, removed int) {
	count := map[string]int{}
	for _, l := range splitLines(a) {
		count[l]++
	}
	for _, l := range splitLines(b) {
		if count[l] > 0 {
			count[l]--
		} else {
			added++
		}
	}
	for _, n := range count {
		removed += n
	}
	return added, removed
}

func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	s := strings.TrimSuffix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	return strings.Split(s, "\n")
}

// toolChanges works out what a write tool did from the states of its paths before and after the call.
// before and after hold the states of "path" (and "to" for move_path). structured is the tool's result.
func toolChanges(tool string, args map[string]any, before, after map[string]fileState, structured any) []FileChange {
	path, _ := args["path"].(string)
	c := FileChange{Source: "tool", Tool: tool}
	switch tool {
	case "write_file":
		b, a := before[path], after[path]
		if !a.exists {
			return nil
		}
		c.Path, c.Before, c.After = path, b.size, a.size
		c.Kind = "changed"
		if !b.exists {
			c.Kind = "created"
		}
		if b.textOK && a.textOK && bytes.Equal(b.text, a.text) {
			return nil // nothing changed
		}
		if a.textOK && (b.textOK || !b.exists) {
			c.Added, c.Removed = lineCounts(b.text, a.text)
			c.Lines = true
		}
	case "make_directory":
		if before[path].exists || !after[path].exists {
			return nil
		}
		c.Kind, c.Path, c.Dir = "mkdir", path, true
	case "delete_path":
		b := before[path]
		if !b.exists || after[path].exists {
			return nil
		}
		c.Kind, c.Path, c.Dir, c.Before = "deleted", path, b.dir, b.size
		if b.textOK {
			c.Removed, c.Lines = len(splitLines(b.text)), true
		}
	case "move_path":
		from, _ := args["from"].(string)
		to, _ := args["to"].(string)
		if !before[from].exists || after[from].exists || !after[to].exists {
			return nil
		}
		c.Kind, c.From, c.Path, c.Dir = "moved", from, to, before[from].dir
		c.Before, c.After = before[from].size, after[to].size
	case "workspace_restore":
		c.Kind = "restored"
		if m, ok := structured.(map[string]any); ok {
			r, _ := m["restored"].(float64)
			d, _ := m["removed"].(float64)
			if r >= 0 && d >= 0 && r+d < 1e9 {
				c.Files = int(r + d)
			}
		}
	default:
		return nil
	}
	return []FileChange{c}
}

// histPaths lists the path arguments whose states toolChanges needs.
func histPaths(tool string, args map[string]any) []string {
	var keys []string
	switch tool {
	case "write_file", "make_directory", "delete_path":
		keys = []string{"path"}
	case "move_path":
		keys = []string{"from", "to"}
	}
	var out []string
	for _, k := range keys {
		if p, ok := args[k].(string); ok && p != "" {
			out = append(out, p)
		}
	}
	return out
}

// recordChanges appends changes to the history of wsID. The caller holds the workspace's sync lock.
// Errors are logged, never returned: the history must not fail the work it describes.
func recordChanges(root, wsID string, now time.Time, changes []FileChange) {
	if len(changes) == 0 || !histEnabled(wsID) {
		return
	}
	var buf bytes.Buffer
	for _, c := range changes {
		c.Time = now.Unix()
		// SECURITY: cleaned and cut, like the activity list (CWE-117, CWE-400).
		c.Path, c.From = activityText(c.Path, histPathChars), activityText(c.From, histPathChars)
		c.Tool = activityText(c.Tool, 64)
		b, err := json.Marshal(c)
		if err != nil {
			continue
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	histMu.Lock()
	defer histMu.Unlock()
	p := histFile(root, wsID)
	// SECURITY: a link standing in for the history file is refused, never followed (CWE-59).
	if st, err := os.Lstat(p); err == nil && !st.Mode().IsRegular() {
		log.Printf("file history: %s is not a regular file; not written", filepath.Base(p))
		return
	} else if err == nil && st.Size()+int64(buf.Len()) > histFileMax {
		compactHistory(p)
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		log.Printf("file history: cannot open the history of %s", wsID)
		return
	}
	defer f.Close()
	if _, err := f.Write(buf.Bytes()); err != nil {
		log.Printf("file history: cannot write the history of %s", wsID)
	}
}

// compactHistory keeps the newest half of a history file, replaced by one rename. histMu is held.
func compactHistory(p string) {
	b, err := readCapped(p, histFileMax*2)
	if err != nil {
		return
	}
	lines := bytes.Split(bytes.TrimRight(b, "\n"), []byte("\n"))
	keep := bytes.Join(lines[len(lines)/2:], []byte("\n"))
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(keep, '\n'), 0o600); err != nil {
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
	}
}

// readCapped reads at most max bytes of a regular file (from its end when it is longer), without following links.
func readCapped(p string, max int64) ([]byte, error) {
	st, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fst, err := f.Stat(); err != nil || !os.SameFile(st, fst) {
		return nil, errors.New("file changed while opening")
	}
	if st.Size() > max {
		if _, err := f.Seek(st.Size()-max, io.SeekStart); err != nil {
			return nil, err
		}
	}
	return io.ReadAll(io.LimitReader(f, max))
}

// dropHistory removes the history of a copy (with the copy). The caller holds the workspace's sync lock.
func dropHistory(root, id string) {
	histMu.Lock()
	defer histMu.Unlock()
	_ = os.Remove(histFile(root, id))
	_ = os.Remove(histFile(root, id) + ".tmp")
}

// HistorySummary is one copy that has a history.
type HistorySummary struct {
	Workspace string `json:"workspace"`
	LastTime  int64  `json:"last_time"` // unix seconds of the last change
	Bytes     int64  `json:"bytes"`     // size of its history file
}

// histWorkspaces lists the copies with a history, most recently changed first.
func histWorkspaces(root string) []HistorySummary {
	entries, err := os.ReadDir(root)
	if err != nil {
		return []HistorySummary{}
	}
	out := []HistorySummary{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, histPrefix) || !strings.HasSuffix(name, histSuffix) || !e.Type().IsRegular() {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, histPrefix), histSuffix)
		if !histEnabled(id) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, HistorySummary{Workspace: id, LastTime: info.ModTime().Unix(), Bytes: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastTime > out[j].LastTime })
	if len(out) > histListMax {
		out = out[:histListMax]
	}
	return out
}

// histList returns at most limit changes of one copy, newest first. A malformed line is skipped.
func histList(root, wsID string, limit int) ([]FileChange, error) {
	if !histEnabled(wsID) {
		return nil, errors.New("invalid workspace id")
	}
	if limit < 1 || limit > histListMax {
		limit = histListDef
	}
	b, err := readCapped(histFile(root, wsID), histReadMax)
	if errors.Is(err, os.ErrNotExist) {
		return []FileChange{}, nil
	}
	if err != nil {
		return nil, err
	}
	var all []FileChange
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64<<10), 64<<10)
	for sc.Scan() {
		var c FileChange
		if json.Unmarshal(sc.Bytes(), &c) == nil && c.Kind != "" {
			all = append(all, c)
		}
	}
	out := make([]FileChange, 0, min(limit, len(all)))
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, all[i])
	}
	return out, nil
}
