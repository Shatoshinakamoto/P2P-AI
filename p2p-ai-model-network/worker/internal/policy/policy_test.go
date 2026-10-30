package policy

import (
	"errors"
	"strings"
	"testing"
)

var d1 = strings.Repeat("a", 64)

func pol() *Policy {
	return &Policy{Enabled: true, TrustedGateways: map[string]struct{}{"gw": {}},
		AllowedDigests: map[string]struct{}{d1: {}}, MaxLoadedModels: 2, MaxContextTokens: 8192,
		MaxGPUUtilPct: 80, MaxTempC: 80}
}

func st(loaded ...string) State {
	m := map[string]struct{}{}
	for _, d := range loaded {
		m[d] = struct{}{}
	}
	return State{LoadedDigests: m}
}

func TestAuthorize(t *testing.T) {
	cases := []struct {
		name string
		p    *Policy
		r    Request
		s    State
		want error
	}{
		{"load ok", pol(), Request{"gw", OpLoadModel, d1, 0}, st(), nil},
		{"disabled", &Policy{}, Request{"gw", OpHealthCheck, "", 0}, st(), ErrDisabled},
		{"untrusted gateway", pol(), Request{"evil", OpHealthCheck, "", 0}, st(), ErrUntrustedGateway},
		{"unknown op denied", pol(), Request{"gw", Operation("EXEC_SHELL"), "", 0}, st(), ErrUnknownOp},
		{"model by name rejected", pol(), Request{"gw", OpLoadModel, "llama3", 0}, st(), ErrBadDigest},
		{"digest not allowlisted", pol(), Request{"gw", OpLoadModel, strings.Repeat("b", 64), 0}, st(), ErrModelNotAllowed},
		{"cap reached", pol(), Request{"gw", OpLoadModel, d1, 0}, st("x", "y"), ErrTooManyModels},
		{"infer not loaded", pol(), Request{"gw", OpRunInference, d1, 10}, st(), ErrNotLoaded},
		{"infer ok", pol(), Request{"gw", OpRunInference, d1, 10}, st(d1), nil},
		{"context too large", pol(), Request{"gw", OpRunInference, d1, 99999}, st(d1), ErrContextTooLarge},
		{"negative context", pol(), Request{"gw", OpRunInference, d1, -1}, st(d1), ErrContextTooLarge},
		{"overheated", pol(), Request{"gw", OpRunInference, d1, 10}, State{LoadedDigests: map[string]struct{}{d1: {}}, TempC: 95}, ErrOverloaded},
		{"unload not loaded", pol(), Request{"gw", OpUnloadModel, d1, 0}, st(), ErrNotLoaded},
		{"cancel ok", pol(), Request{"gw", OpCancelJob, "", 0}, st(), nil},
	}
	for _, c := range cases {
		got := c.p.Authorize(c.r, c.s)
		if !errors.Is(got, c.want) && !(got == nil && c.want == nil) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
