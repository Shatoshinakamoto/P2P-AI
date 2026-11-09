package node

// Model disk quota for load_model pulls (NODE-SPEC section 4.1; shared vectors "pull_quota").
//
// Purpose: with allow_pull a signed load_model for a model that is not installed makes the provider's Ollama
// download it. Without a bound, a gateway (or anyone holding its signing key) could fill the provider's disk. Config
// max_model_disk_gb sets how much disk the installed models may use; PullQuota decides, step by step, whether a pull
// may start, go on, and be kept.
//
// Inputs / trust boundaries: the operator's config (trusted), the node's own Ollama /api/tags sizes and /api/pull
// progress objects (the provider's own backend; every field is type-checked before use).
// Outputs: a verdict string ("" = go on) that node.go maps to a command result with PullResult.
//
// Security controls:
//   - CWE-400 / CWE-770: no quota refuses every pull (deny by default); a pull is refused when the installed models
//     already fill the quota, stopped as soon as its announced layer sizes would cross it, and the result is checked
//     again against /api/tags afterwards.
//   - CWE-1284 / CWE-20 / CWE-190: only a string digest with a numeric total >= 0 counts (encoding/json gives bool
//     for true/false, so a boolean never passes the float64 assertion); totals are floored and capped at 2^51 before
//     the int64 conversion (a float64 above the int64 range converts to an undefined value); at most 64 layers;
//     the installed-size sum saturates at 2^62, so no sum here can overflow int64.
//
// Dependencies: Go standard library only (math).

import "math"

const (
	// MaxModelDiskGB is the config upper bound for max_model_disk_gb (2^50 bytes, far above any disk).
	MaxModelDiskGB = 1048576
	// pullTotalCap is above every quota and small enough that 64 of them plus usedCap still fit in int64.
	pullTotalCap = int64(1) << 51
	// usedCap is where UsedBytes stops adding (NODE-SPEC 4.1 allows it; no verdict changes).
	usedCap       = int64(1) << 62
	pullMaxLayers = 64

	QuotaUnset    = "disk_quota_unset"
	QuotaExceeded = "disk_quota_exceeded"
	PullFailed    = "pull_failed"
)

// PullResult maps a verdict to the command result code and message NODE-SPEC section 4.1 lists.
func PullResult(verdict string) (code, msg string) {
	switch verdict {
	case QuotaUnset:
		return "permission_denied", QuotaUnset
	case QuotaExceeded:
		return "resource_exhausted", QuotaExceeded
	default:
		return "internal", "pull failed"
	}
}

// QuotaBytes is floor(max_model_disk_gb * 2^30) for a validated config value (0..MaxModelDiskGB).
func QuotaBytes(gb float64) int64 {
	if !(gb > 0) {
		return 0
	}
	return int64(math.Floor(gb * (1 << 30)))
}

// capSize maps a JSON number from /api/tags to the size the quota counts: not positive (or NaN) = 0, floored,
// at most 2^51. SECURITY: checked before the int64 conversion, which is undefined above the int64 range (CWE-190).
func capSize(v float64) int64 {
	if !(v > 0) {
		return 0
	}
	if v > float64(pullTotalCap) {
		return pullTotalCap
	}
	return int64(v) // truncation = floor for a positive value
}

// UsedBytes sums the installed models' sizes (Tag.Size is already capSize'd by Ollama.Tags), saturating at 2^62.
func UsedBytes(tags []Tag) int64 {
	var total int64
	for _, t := range tags {
		s := t.Size
		if s <= 0 {
			continue
		}
		if s > pullTotalCap {
			s = pullTotalCap
		}
		// SECURITY: saturate instead of wrapping; every quota is far below usedCap (CWE-190).
		if total += s; total > usedCap {
			total = usedCap
		}
	}
	return total
}

// PullQuota holds the quota steps for one pull: Start, then Feed per progress object, then Finish after the stream.
// Each method returns "" to go on, or QuotaUnset, QuotaExceeded or PullFailed. Not safe for concurrent use; node.go
// runs one pull at a time under modelMu.
type PullQuota struct {
	quota, used int64
	layers      map[string]int64
	success     bool
}

// NewPullQuota takes the quota in bytes (0 = none set) and the bytes the installed models use before the pull.
func NewPullQuota(quota, used int64) *PullQuota {
	return &PullQuota{quota: quota, used: used, layers: map[string]int64{}}
}

// Start decides whether the pull may begin at all.
func (q *PullQuota) Start() string {
	// SECURITY: deny by default; a pull needs an explicit quota (CWE-770).
	if q.quota <= 0 {
		return QuotaUnset
	}
	if q.used >= q.quota {
		return QuotaExceeded
	}
	return ""
}

// Feed checks one /api/pull progress object.
func (q *PullQuota) Feed(ev map[string]any) string {
	// A JSON null decodes to a nil interface, so "error": null is not an error.
	if ev["error"] != nil {
		return PullFailed
	}
	if s, ok := ev["status"].(string); ok && s == "success" {
		q.success = true
	}
	d, okD := ev["digest"].(string)
	t, okT := ev["total"].(float64) // SECURITY: a JSON bool is a Go bool, never a float64 (CWE-1287)
	if !okD || !okT || !(t >= 0) {
		return ""
	}
	ti := pullTotalCap
	if t <= float64(pullTotalCap) {
		ti = int64(math.Floor(t))
	}
	cur, seen := q.layers[d]
	if !seen {
		// SECURITY: a bounded layer table (CWE-770).
		if len(q.layers) >= pullMaxLayers {
			return PullFailed
		}
	}
	q.layers[d] = max(cur, ti) // a layer keeps the largest total reported for it
	sum := q.used
	for _, v := range q.layers {
		sum += v // at most 2^62 + 64 * 2^51 < 2^63
	}
	// SECURITY: stop the download before it can cross the quota (CWE-400).
	if sum > q.quota {
		return QuotaExceeded
	}
	return ""
}

// Finish checks the end of the stream and the installed size read again from /api/tags.
func (q *PullQuota) Finish(usedAfter int64) string {
	if !q.success {
		return PullFailed
	}
	if usedAfter > q.quota {
		return QuotaExceeded
	}
	return ""
}
