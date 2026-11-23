package gateway

// commit_patch.go -- the patch of a checkpoint (git_commit mode "patch", docs/features/git-commit-tool.md): what
// changed from the previous checkpoint to this one, as a `git format-patch` style email that `git am` (or
// `git apply`) takes.
//
//	GET /v1/projects/{id}/checkpoints/{checkpoint id}/patch   text/plain patch   (viewer)
//
// How it works: both checkpoints are snapshots, so their manifests and file records are kept (a snapshot holds its
// records). For each path that differs, the two files are read from the attachment store and compared line by line
// (Myers' O(ND) diff, bounded); hunks get three lines of context. The first checkpoint of a project is git_commit's
// "starting point" (commit_tools.go), whose patch adds every file, like a root commit.
//
// Inputs / trust boundaries: the files are project content (untrusted bytes); the message is the cleaned commit
// message (commit_tools.go). The output is text the person applies to their own repository.
//
// SECURITY:
//   - Access: the viewer role on the project, checked by loadSnapshot's caller (OWASP API1, CWE-639).
//   - Paths come from validated manifests (relative, no "..", checkManifestPaths), so a patch can never name a path
//     outside the repository it is applied to (CWE-22); `git apply` checks that again.
//   - Header injection (CWE-93): the subject is one line without control characters; body lines that would end the
//     message early ("---" alone, a "diff --git" start) are indented by one space.
//   - Bounded (CWE-400, CWE-770): files over patchMaxFileBytes or patchMaxLines, binary files (a NUL byte or invalid
//     UTF-8) and diffs needing more than patchMaxEdits edits are not inlined; they are listed in the message
//     instead, so the patch never silently leaves a change out. The whole patch stops at patchMaxBytes.
//   - Served as text/plain with nosniff and no-store, as an attachment (CWE-79, CWE-524).
//
// Dependencies: standard library only.

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	patchMaxFileBytes = 1 << 20
	patchMaxLines     = 20000
	patchMaxEdits     = 4000
	patchMaxBytes     = 8 << 20
	patchContext      = 3
)

// patchFile reads one manifest entry's bytes, or ok=false when it cannot be inlined (too big, binary, unreadable).
func (g *Gateway) patchFile(pr *Project, e *WorkspaceEntry) ([]string, bool, bool) {
	if e == nil {
		return nil, true, true
	}
	if e.Size > patchMaxFileBytes {
		return nil, false, false
	}
	path, _, err := g.AttachmentStore.ContentPath(pr.recordOwner(), e.FileID)
	if err != nil {
		return nil, false, false
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) > patchMaxFileBytes || bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return nil, false, false
	}
	if len(b) == 0 {
		return []string{}, true, true
	}
	endsNL := b[len(b)-1] == '\n'
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) > patchMaxLines {
		return nil, false, false
	}
	return lines, endsNL, true
}

// diffOps is the edit script of a and b: for each step 0 (keep), -1 (delete from a) or +1 (insert from b), or nil
// when more than maxEdits edits are needed. Myers' greedy O((N+M)D) algorithm.
func diffOps(a, b []string, maxEdits int) []int8 {
	n, m := len(a), len(b)
	max := n + m
	if max > 2*patchMaxLines {
		return nil
	}
	if maxEdits < max {
		max = maxEdits
	}
	off := max + 1
	v := make([]int, 2*max+3)
	var trace [][]int
	for d := 0; d <= max; d++ {
		snap := make([]int, len(v))
		copy(snap, v)
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x, y = x+1, y+1
			}
			v[off+k] = x
			if x >= n && y >= m {
				return backtrack(trace, a, b, d, off)
			}
		}
	}
	return nil
}

func backtrack(trace [][]int, a, b []string, d, off int) []int8 {
	ops := []int8{} // never nil: nil means "too many edits" to the caller
	x, y := len(a), len(b)
	for ; d > 0; d-- {
		v := trace[d]
		k := x - y
		var pk int
		if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := v[off+pk]
		py := px - pk
		for x > px && y > py {
			ops = append(ops, 0)
			x, y = x-1, y-1
		}
		if x == px {
			ops = append(ops, 1)
		} else {
			ops = append(ops, -1)
		}
		x, y = px, py
	}
	for x > 0 && y > 0 {
		ops = append(ops, 0)
		x, y = x-1, y-1
	}
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}
	return ops
}

// unifiedHunks writes the hunks of ops over a and b with patchContext lines of context.
//
// a and b may end with a noNewline-marked line; it is written with git's "\\ No newline at end of file".
func unifiedHunks(sb *strings.Builder, a, b []string, ops []int8) {
	type line struct {
		op   int8
		text string
		ai   int // index in a (keep, delete) or -1
		bi   int // index in b (keep, insert) or -1
	}
	var ls []line
	ai, bi := 0, 0
	for _, op := range ops {
		switch op {
		case 0:
			ls = append(ls, line{0, a[ai], ai, bi})
			ai, bi = ai+1, bi+1
		case -1:
			ls = append(ls, line{-1, a[ai], ai, -1})
			ai++
		case 1:
			ls = append(ls, line{1, b[bi], -1, bi})
			bi++
		}
	}
	for i := 0; i < len(ls); {
		if ls[i].op == 0 {
			i++
			continue
		}
		start := max(0, i-patchContext)
		end := i
		for end < len(ls) {
			if ls[end].op != 0 {
				end++
				continue
			}
			run := end
			for run < len(ls) && ls[run].op == 0 {
				run++
			}
			if run == len(ls) || run-end > 2*patchContext {
				end = min(len(ls), end+patchContext)
				break
			}
			end = run
		}
		aStart, bStart, aLen, bLen := -1, -1, 0, 0
		for _, l := range ls[start:end] {
			if l.op != 1 {
				if aStart < 0 {
					aStart = l.ai
				}
				aLen++
			}
			if l.op != -1 {
				if bStart < 0 {
					bStart = l.bi
				}
				bLen++
			}
		}
		// Line numbers are 1-based; an empty side starts at the line before (0 for an empty file).
		hdr := func(st, n int) string {
			if n == 0 {
				return fmt.Sprintf("%d,0", st)
			}
			if n == 1 {
				return fmt.Sprintf("%d", st+1)
			}
			return fmt.Sprintf("%d,%d", st+1, n)
		}
		// A side with no line in the hunk starts after the lines of that side before it (git's "-N,0").
		as, bs := aStart, bStart
		if as < 0 || bs < 0 {
			na, nb := 0, 0
			for _, l := range ls[:start] {
				if l.op != 1 {
					na++
				}
				if l.op != -1 {
					nb++
				}
			}
			if as < 0 {
				as = na
			}
			if bs < 0 {
				bs = nb
			}
		}
		fmt.Fprintf(sb, "@@ -%s +%s @@\n", hdr(as, aLen), hdr(bs, bLen))
		for _, l := range ls[start:end] {
			p := " "
			if l.op == -1 {
				p = "-"
			} else if l.op == 1 {
				p = "+"
			}
			// noNewline marks a last line without a line break (buildPatch), so it never equals the same text with one.
			text, noNL := strings.CutSuffix(l.text, noNewline)
			sb.WriteString(p + text + "\n")
			if noNL {
				sb.WriteString("\\ No newline at end of file\n")
			}
		}
		i = end
	}
}

// noNewline is appended to a file's last line when the file does not end with a line break. Files with a NUL byte
// are never inlined (patchFile), so it cannot clash with real text.
const noNewline = "\x00"

// buildPatch writes the patch from manifest old to manifest cur (both of project pr) with the checkpoint's message.
// It returns the patch and the paths listed as not included.
func (g *Gateway) buildPatch(pr *Project, meta SnapshotMeta, old, cur map[string]*WorkspaceEntry) ([]byte, []string) {
	paths := map[string]bool{}
	for p := range old {
		paths[p] = true
	}
	for p := range cur {
		paths[p] = true
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		o, c := old[p], cur[p]
		if o != nil && c != nil && o.SHA256 == c.SHA256 && o.Size == c.Size {
			continue
		}
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)
	var diffs strings.Builder
	var skipped []string
	for _, p := range sorted {
		o, c := old[p], cur[p]
		a, aNL, okA := g.patchFile(pr, o)
		b, bNL, okB := g.patchFile(pr, c)
		var ops []int8
		if okA && !aNL && len(a) > 0 {
			a[len(a)-1] += noNewline
		}
		if okB && !bNL && len(b) > 0 {
			b[len(b)-1] += noNewline
		}
		if okA && okB {
			ops = diffOps(a, b, patchMaxEdits)
		}
		if ops == nil || diffs.Len() > patchMaxBytes {
			skipped = append(skipped, p)
			continue
		}
		fmt.Fprintf(&diffs, "diff --git a/%s b/%s\n", p, p)
		if len(ops) == 0 {
			// An empty file added or deleted: git writes the mode line only, no ---/+++ lines and no hunk.
			if o == nil {
				diffs.WriteString("new file mode 100644\n")
			} else {
				diffs.WriteString("deleted file mode 100644\n")
			}
			continue
		}
		switch {
		case o == nil:
			fmt.Fprintf(&diffs, "new file mode 100644\n--- /dev/null\n+++ b/%s\n", p)
		case c == nil:
			fmt.Fprintf(&diffs, "deleted file mode 100644\n--- a/%s\n+++ /dev/null\n", p)
		default:
			fmt.Fprintf(&diffs, "--- a/%s\n+++ b/%s\n", p, p)
		}
		unifiedHunks(&diffs, a, b, ops)
	}
	subject, body, _ := strings.Cut(meta.Message, "\n")
	var sb strings.Builder
	fmt.Fprintf(&sb, "From %s Mon Sep 17 00:00:00 2001\n", strings.Repeat("0", 40))
	sb.WriteString("From: P2P-AI checkpoint <checkpoint@p2p-ai.invalid>\n")
	fmt.Fprintf(&sb, "Date: %s\n", time.Unix(meta.CreatedAt, 0).UTC().Format(time.RFC1123Z))
	fmt.Fprintf(&sb, "Subject: [PATCH] %s\n\n", strings.TrimSpace(subject))
	if body = strings.Trim(body, "\n"); body != "" {
		for _, l := range strings.Split(body, "\n") {
			// SECURITY: a line that git would read as the end of the message or the start of the diff (CWE-93).
			if l == "---" || strings.HasPrefix(l, "diff --git ") || strings.HasPrefix(l, "From ") {
				l = " " + l
			}
			sb.WriteString(l + "\n")
		}
		sb.WriteString("\n")
	}
	fmt.Fprintf(&sb, "P2P-AI checkpoint %s, project version %d.\n", meta.ID, meta.Version)
	if len(skipped) > 0 {
		sb.WriteString("Not included (binary, too large or too many changes; take them from the checkpoint):\n")
		for _, p := range skipped {
			sb.WriteString("  " + p + "\n")
		}
	}
	sb.WriteString("---\n\n")
	sb.WriteString(diffs.String())
	sb.WriteString("-- \nP2P-AI\n")
	return []byte(sb.String()), skipped
}

// checkpointPatchFor builds the patch of checkpoint cid of project pr (already loaded with the caller's access).
func (g *Gateway) checkpointPatchFor(pr *Project, cid string) ([]byte, []string, *apiErr) {
	var meta *SnapshotMeta
	for i := range pr.Snapshots {
		if pr.Snapshots[i].ID == cid && pr.Snapshots[i].Kind == snapshotKindCheckpoint {
			meta = &pr.Snapshots[i]
		}
	}
	if meta == nil {
		return nil, nil, newErr(404, "checkpoint not found", "not_found")
	}
	cur, e := g.loadSnapshot(pr, cid)
	if e != nil {
		return nil, nil, e
	}
	old := map[string]*WorkspaceEntry{}
	if meta.Prev != "" {
		if old, e = g.loadSnapshot(pr, meta.Prev); e != nil {
			// The previous checkpoint was deleted: a patch against nothing would be wrong, so say so instead.
			return nil, nil, newErr(409, "the previous checkpoint was deleted, so this checkpoint has no patch", "failed_precondition")
		}
	}
	b, skipped := g.buildPatch(pr, *meta, old, cur)
	return b, skipped, nil
}

// checkpointPatch serves GET /v1/projects/{id}/checkpoints/{cid}/patch.
//
// SECURITY: projects.Get checks that the key is at least a viewer of the project (OWASP API1); the checkpoint id is
// matched against the project's own list, never used as a path before that (CWE-22).
func (g *Gateway) checkpointPatch(w http.ResponseWriter, k *APIKey, id, cid string) *apiErr {
	pr, _, err := g.projects.Get(k.ID, id)
	if err != nil {
		return projectErr(err)
	}
	b, _, e := g.checkpointPatchFor(pr, cid)
	if e != nil {
		return e
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Disposition", contentDisposition("checkpoint-"+cid+".patch"))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-store")
	w.WriteHeader(200)
	_, _ = w.Write(b)
	return nil
}
