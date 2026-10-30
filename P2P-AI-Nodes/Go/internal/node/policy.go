package node

// Local resource policy gate (NODE-SPEC section 4). SECURITY: deny by default, closed op set, hard 2-model cap.

import "regexp"

type Policy struct {
	Enabled          bool     `json:"enabled"`
	Mode             string   `json:"mode"`
	TrustedGateways  []string `json:"trusted_gateways"`
	AllowedDigests   []string `json:"allowed_digests"`
	MaxLoadedModels  int      `json:"max_loaded_models"`
	MaxContextTokens float64  `json:"max_context_tokens"`
	MaxGPUUtilPct    float64  `json:"max_gpu_util_pct"`
	MaxCPUUtilPct    float64  `json:"max_cpu_util_pct"`
	MaxTempC         float64  `json:"max_temp_c"`
}

type PState struct {
	Loaded     []string `json:"loaded"`
	GPUUtilPct float64  `json:"gpu_util_pct"`
	CPUUtilPct float64  `json:"cpu_util_pct"`
	TempC      float64  `json:"temp_c"`
}

type PRequest struct {
	GatewayID     string  `json:"gateway_id"`
	Op            string  `json:"op"`
	ModelDigest   string  `json:"model_digest"`
	ContextTokens float64 `json:"context_tokens"`
	Origin        string  `json:"origin"`
}

var hexDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

var originAllowed = map[string][]string{"PRIVATE": {"owner"}, "TRUSTED": {"owner", "trusted"}, "ADMIN_ONLY": {"admin"}}

func Authorize(p Policy, r PRequest, s PState) string {
	if !p.Enabled || p.Mode == "DISABLED" {
		return "disabled"
	}
	if !contains(p.TrustedGateways, r.GatewayID) {
		return "untrusted_gateway"
	}
	switch r.Op {
	case "HEALTH_CHECK", "CANCEL_JOB":
		return "ok"
	case "LOAD_MODEL":
		if !hexDigest.MatchString(r.ModelDigest) {
			return "bad_digest"
		}
		if !contains(p.AllowedDigests, r.ModelDigest) {
			return "model_not_allowed"
		}
		cap := min(p.MaxLoadedModels, HardMaxModel)
		if !contains(s.Loaded, r.ModelDigest) && len(s.Loaded) >= cap {
			return "too_many_models"
		}
		return "ok"
	case "UNLOAD_MODEL":
		if contains(s.Loaded, r.ModelDigest) {
			return "ok"
		}
		return "not_loaded"
	case "RUN_INFERENCE":
		if allowed, ok := originAllowed[p.Mode]; ok {
			o := r.Origin
			if o == "" {
				o = "public"
			}
			if !contains(allowed, o) {
				return "origin_denied"
			}
		}
		if !contains(s.Loaded, r.ModelDigest) {
			return "not_loaded"
		}
		if r.ContextTokens < 0 || r.ContextTokens > p.MaxContextTokens {
			return "context_too_large"
		}
		if s.GPUUtilPct > p.MaxGPUUtilPct || s.CPUUtilPct > p.MaxCPUUtilPct || s.TempC > p.MaxTempC {
			return "overloaded"
		}
		return "ok"
	}
	return "unknown_op" // SECURITY: anything outside the closed set is denied
}
