package node

// nxm_slices.go — NR-21 node half: advertise the NEXUS model slices this machine can serve as a stage of a
// distributed (layer-split) run, so a gateway can build a signed P2PGPU-PLAN-V1 plan from them (gateway
// nxm_plans.go, POST /v1/admin/plans/auto). Sent as capabilities
//
//	nxm_slices = [{"model_sha256": "<64 hex>", "layer_count": N, "layer_begin": a, "layer_end": b,
//	               "device_index": d, "format": "nxm|nexus|gguf", "stage_peer_id": "<worker --peer-id>"}]
//
// The node does not run the stage worker itself: the owner runs the NEXUS `p2pg_stage` worker (or the C++ stage
// worker) against the same model file, with the same --peer-id, and that worker checks every plan's signature and
// model digest. This file only tells the gateway what the owner declared.
//
// Security: off by default (no `nxm_slices` in the config). Every entry is checked at start and a bad one stops the
// start (fail closed, NIST CM-6, CWE-20): digest 64 lower-case hex, 1 <= layer_count <= 4096, 0 <= begin < end <=
// layer_count, device 0..1023, format from a closed list, stage peer id in the worker's id syntax; at most 16
// entries (CWE-400). No file paths or names leave the machine (CWE-200): only digests and numbers.
// Dependencies: Go standard library only.

import (
	"regexp"
)

const (
	nxmSlicesMax    = 16
	nxmMaxLayers    = 4096 // the plan format's kMaxLayers
	nxmMaxDevice    = 1023
	nxmStagePeerMax = 128
)

var (
	nxmDigestRe    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	nxmStagePeerRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`) // the stage worker's --peer-id syntax
)

// NxmSlice is one declared slice (config key nxm_slices).
type NxmSlice struct {
	ModelSHA256 string `json:"model_sha256"`
	LayerCount  int    `json:"layer_count"`
	LayerBegin  int    `json:"layer_begin"`
	LayerEnd    int    `json:"layer_end"`
	DeviceIndex int    `json:"device_index"`
	Format      string `json:"format"`
	// StagePeerID is the --peer-id the owner gives the stage worker; "" = the node's own peer id.
	StagePeerID string `json:"stage_peer_id"`
}

// checkNxmSlices validates the configured slices (called from Config.Validate).
//
// Returns: nil, or a config error naming the problem (never a value from the file beyond its index).
// Security: strict allow-lists before anything reaches the gateway (CWE-20); bounded list (CWE-400).
func checkNxmSlices(list []NxmSlice) error {
	if len(list) > nxmSlicesMax {
		return cfgErr("nxm_slices lists more than %d slices", nxmSlicesMax)
	}
	seen := map[string]bool{}
	for i, s := range list {
		if !nxmDigestRe.MatchString(s.ModelSHA256) {
			return cfgErr("nxm_slices[%d].model_sha256 must be 64 lower-case hex characters", i)
		}
		if s.LayerCount < 1 || s.LayerCount > nxmMaxLayers || s.LayerBegin < 0 || s.LayerEnd <= s.LayerBegin || s.LayerEnd > s.LayerCount {
			return cfgErr("nxm_slices[%d]: need 1 <= layer_count <= %d and 0 <= layer_begin < layer_end <= layer_count", i, nxmMaxLayers)
		}
		if s.DeviceIndex < 0 || s.DeviceIndex > nxmMaxDevice {
			return cfgErr("nxm_slices[%d].device_index must be 0..%d", i, nxmMaxDevice)
		}
		switch s.Format {
		case "nxm", "nexus", "gguf":
		default:
			return cfgErr("nxm_slices[%d].format must be nxm, nexus or gguf", i)
		}
		if s.StagePeerID != "" && !nxmStagePeerRe.MatchString(s.StagePeerID) {
			return cfgErr("nxm_slices[%d].stage_peer_id must match [A-Za-z0-9._:-]{1,128}", i)
		}
		// One slice per model digest: the plan format gives each peer one stage of one model.
		if seen[s.ModelSHA256] {
			return cfgErr("nxm_slices[%d]: a model digest is listed twice", i)
		}
		seen[s.ModelSHA256] = true
	}
	return nil
}

// nxmSlicesWire returns the `nxm_slices` capability list, or nil when none is configured.
func nxmSlicesWire(list []NxmSlice) []map[string]any {
	if len(list) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(list))
	for _, s := range list {
		m := map[string]any{"model_sha256": s.ModelSHA256, "layer_count": s.LayerCount, "layer_begin": s.LayerBegin,
			"layer_end": s.LayerEnd, "device_index": s.DeviceIndex, "format": s.Format}
		if s.StagePeerID != "" {
			m["stage_peer_id"] = s.StagePeerID
		}
		out = append(out, m)
	}
	return out
}
