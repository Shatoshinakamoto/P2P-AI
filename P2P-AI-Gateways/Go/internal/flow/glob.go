package flow

// glob.go -- the include/exclude patterns of sync rules (design 5.3).
//
// Syntax: "/"-separated segments; "*" matches any run of characters inside one segment, "?" one
// character, a whole segment "**" matches zero or more segments. Nothing else is special.
//
// SECURITY: patterns are never turned into regular expressions. Matching is dynamic programming
// over segments and characters, so the cost is bounded by pattern length times path length; with
// the length caps below a hostile pattern cannot cause catastrophic backtracking (CWE-1333,
// CWE-400). Patterns are relative and cannot contain ".." (CWE-22).

import "strings"

const maxDoubleStar = 4

// ValidGlob reports whether s is an allowed pattern.
func ValidGlob(s string) bool {
	if s == "" || len(s) > MaxGlobLen || strings.HasPrefix(s, "/") || strings.Contains(s, "//") {
		return false
	}
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("._-/*?@+~ ", r)
		if !ok {
			return false
		}
	}
	stars := 0
	for _, seg := range strings.Split(s, "/") {
		if seg == ".." || seg == "." {
			return false
		}
		if seg == "**" {
			stars++
		} else if strings.Contains(seg, "**") {
			return false // "**" only as a whole segment
		}
	}
	return stars <= maxDoubleStar
}

// Match reports whether a workspace path (relative, "/"-separated) matches the pattern. A pattern
// that ends in "/**" also matches the folder itself.
func Match(pattern, path string) bool {
	ps := strings.Split(pattern, "/")
	ss := strings.Split(path, "/")
	// dp[i][j]: ps[i:] matches ss[j:].
	n, m := len(ps), len(ss)
	dp := make([][]bool, n+1)
	for i := range dp {
		dp[i] = make([]bool, m+1)
	}
	dp[n][m] = true
	for i := n - 1; i >= 0; i-- {
		for j := m; j >= 0; j-- {
			if ps[i] == "**" {
				dp[i][j] = dp[i+1][j] || (j < m && dp[i][j+1])
				continue
			}
			dp[i][j] = j < m && matchSegment(ps[i], ss[j]) && dp[i+1][j+1]
		}
	}
	return dp[0][0]
}

// matchSegment matches one segment with "*" and "?" using the linear two-pointer method.
func matchSegment(p, s string) bool {
	pi, si := 0, 0
	star, mark := -1, 0
	for si < len(s) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == s[si]):
			pi++
			si++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, si
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			si = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// DefaultExclude are the build outputs and caches never synced (design 5.3).
var DefaultExclude = []string{
	".git/**", "**/node_modules/**", "**/target/**", "**/bin/**", "**/obj/**", "**/dist/**",
	"**/__pycache__/**", "**/.venv/**",
}

// Included reports whether a path is synced under the include and exclude lists. An empty
// include list means everything; excludes (plus DefaultExclude) always win.
func Included(path string, include, exclude []string) bool {
	for _, e := range DefaultExclude {
		if Match(e, path) {
			return false
		}
	}
	for _, e := range exclude {
		if Match(e, path) {
			return false
		}
	}
	if len(include) == 0 {
		return true
	}
	for _, in := range include {
		if Match(in, path) {
			return true
		}
	}
	return false
}
