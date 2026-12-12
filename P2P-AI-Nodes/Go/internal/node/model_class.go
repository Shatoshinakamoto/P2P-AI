// model_class.go (node) - ADR-039 M3: the node works out its own model class, so its owner configures nothing.
//
// Purpose: a Dev-Orchestrator puts each node in a slot pool by the class of the biggest model it serves (small under
// 30B parameters, medium 30B to under 600B, big 600B or more; plan section 4.1). Instead of asking the owner, the node
// reads each loaded model's parameter count from its own backend (/api/show, the same allow-listed read as the
// model_info command) and reports it:
//   - every `loaded` entry (capabilities and heartbeat status) gets `params_b`, the size in billions of parameters;
//   - the capabilities get `model_class: {model, params_b, class}` for the biggest model;
//   - the node logs its class once each time it changes, so the owner can see it.
//
// The gateway uses the reported size only to choose where the node waits; it measures the class itself before a slot
// is used (gateway orchestrator_slots.go), so a wrong report gains nothing.
//
// How it works: sizes are cached by digest (the same digest is the same model file, so its size never changes).
// Capabilities, sent once per sign-in, look sizes up at once (bounded by the backend's model_info timeout); the
// heartbeat uses the cache only and starts at most one background lookup, so a slow backend never delays a heartbeat.
//
// Inputs / trust boundaries: the backend's /api/show answer (passed through reduceModelInfo's allow-list).
// Outputs: params_b and model_class on the wire, one log line per class change (model name and size only).
// Security: CWE-20 (strict number checks, sizes bounded to (0, 100000) billion), CWE-400 / CWE-770 (bounded cache,
// one background lookup at a time, a failed digest is not retried for a minute), CWE-200 (only models this node may
// serve are reported, as loaded() already filters).
// Dependencies: Go standard library only.
package node

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"sync"
	"time"
)

const (
	// classCacheMax bounds the size cache (CWE-770).
	classCacheMax = 128
	// classRetryAfter is how long a digest whose size could not be read waits before the next try.
	classRetryAfter = time.Minute
	// classMaxB bounds a reported size in billions of parameters (CWE-20).
	classMaxB = 100000.0
)

// sizeCache holds parameter counts by digest. It is shared by every upstream session of the process: a digest is a
// content address, so its size is the same whoever asks.
type sizeCache struct {
	mu       sync.Mutex
	sizes    map[string]float64   // digest -> billions of parameters
	failed   map[string]time.Time // digest -> last failed lookup
	inFlight bool                 // one background lookup at a time
	class    string               // last class logged ("" = none yet)
	// kv holds each digest's KV-cache bytes per token of context (ADR-048 D2, runtime_hints.go kvBytesPerToken),
	// read from the same /api/show answer as the size; a digest with no usable figure is not in the map.
	kv map[string]int64
}

var modelSizes = &sizeCache{sizes: map[string]float64{}, failed: map[string]time.Time{}}

// ModelClass is the slot class of a model of b billion parameters (ADR-039 choice O2).
func ModelClass(b float64) string {
	switch {
	case b >= 600:
		return "big"
	case b >= 30:
		return "medium"
	}
	return "small"
}

// paramsFromInfo reads billions of parameters from a reduced model_info record: general.parameter_count, else
// details.parameter_size ("70.6B", "567M", "1.2T"). 0 when neither gives a usable number.
func paramsFromInfo(rec map[string]any) float64 {
	if info, ok := rec["model_info"].(map[string]any); ok {
		if f, ok := info["general.parameter_count"].(float64); ok && f > 0 {
			return boundB(f / 1e9)
		}
	}
	d, _ := rec["details"].(map[string]any)
	s, _ := d["parameter_size"].(string)
	if s == "" {
		return 0
	}
	mult := 1e-9
	switch s[len(s)-1] {
	case 'K':
		mult, s = 1e-6, s[:len(s)-1]
	case 'M':
		mult, s = 1e-3, s[:len(s)-1]
	case 'B':
		mult, s = 1, s[:len(s)-1]
	case 'T':
		mult, s = 1e3, s[:len(s)-1]
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return boundB(f * mult)
}

// boundB keeps a size only when it is a finite number in (0, classMaxB); 0 otherwise (CWE-20).
func boundB(b float64) float64 {
	if math.IsNaN(b) || math.IsInf(b, 0) || b <= 0 || b >= classMaxB {
		return 0
	}
	return math.Round(b*1000) / 1000
}

// lookup asks the backend for m's size and caches it. Returns 0 when it cannot be read.
func (c *sizeCache) lookup(o *Ollama, m Running) float64 {
	raw, err := o.Show(m.Name, modelInfoTimeout)
	b := 0.0
	if err == nil {
		b = paramsFromInfo(reduceModelInfo(raw))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if b == 0 {
		if len(c.failed) >= classCacheMax {
			c.failed = map[string]time.Time{}
		}
		c.failed[m.Digest] = time.Now()
		return 0
	}
	if len(c.sizes) >= classCacheMax {
		c.sizes = map[string]float64{} // all digests re-read on demand; bounded (CWE-770)
	}
	c.sizes[m.Digest] = b
	delete(c.failed, m.Digest)
	// ADR-048 D2: the KV bytes per token come from the same allow-listed record; bounded like sizes (CWE-770).
	if kv := kvBytesPerToken(reduceModelInfo(raw)); kv > 0 {
		if c.kv == nil || len(c.kv) >= classCacheMax {
			c.kv = map[string]int64{}
		}
		c.kv[m.Digest] = kv
	}
	return b
}

// sizesOf returns the known sizes of l by digest. With wait, missing sizes are looked up now (capabilities); without,
// at most one missing size is looked up in the background for a later heartbeat.
func (n *Node) sizesOf(l []Running, wait bool) map[string]float64 {
	c := modelSizes
	out := map[string]float64{}
	var missing []Running
	c.mu.Lock()
	for _, m := range l {
		if b, ok := c.sizes[m.Digest]; ok {
			out[m.Digest] = b
		} else if t, failed := c.failed[m.Digest]; m.Digest != "" && (!failed || time.Since(t) > classRetryAfter) {
			missing = append(missing, m)
		}
	}
	start := !wait && len(missing) > 0 && !c.inFlight
	if start {
		c.inFlight = true
	}
	c.mu.Unlock()
	switch {
	case wait:
		for _, m := range missing {
			if b := c.lookup(n.Ol, m); b > 0 {
				out[m.Digest] = b
			}
		}
	case start:
		go func(m Running) {
			c.lookup(n.Ol, m)
			c.mu.Lock()
			c.inFlight = false
			c.mu.Unlock()
		}(missing[0])
	}
	return out
}

// loadedWireSized is loadedWire with each model's params_b when it is known, and (ADR-048 D2 / D32) its KV bytes per
// token and loaded context size when known. Older gateways ignore the extra keys.
func loadedWireSized(l []Running, sizes map[string]float64) []map[string]any {
	out := loadedWire(l)
	modelSizes.mu.Lock()
	defer modelSizes.mu.Unlock()
	for i, m := range l {
		if b, ok := sizes[m.Digest]; ok {
			out[i]["params_b"] = b
		}
		if kv, ok := modelSizes.kv[m.Digest]; ok {
			out[i]["kv_bytes_per_token"] = kv
		}
		if m.CtxTokens > 0 {
			out[i]["context_tokens"] = m.CtxTokens
		}
	}
	return out
}

// modelClassWire is the capabilities' model_class record for the biggest model with a known size (nil when none),
// and logs the class once each time it changes.
func modelClassWire(l []Running, sizes map[string]float64) map[string]any {
	best, bestB := "", 0.0
	for _, m := range l {
		if b := sizes[m.Digest]; b > bestB || (b == bestB && b > 0 && m.Name < best) {
			best, bestB = m.Name, b
		}
	}
	if best == "" {
		return nil
	}
	class := ModelClass(bestB)
	c := modelSizes
	c.mu.Lock()
	changed := c.class != class
	c.class = class
	c.mu.Unlock()
	if changed {
		// Model name and size only: no prompt, path or key (CWE-532).
		fmt.Fprintf(os.Stderr, "node: model class %s (%s, %gB parameters), measured from the backend\n", class, best, bestB)
	}
	return map[string]any{"model": best, "params_b": bestB, "class": class}
}
