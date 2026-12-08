// nxm_slices_test.go - NR-21 node half (nxm_slices.go): declared slices are checked strictly at start (fail closed)
// and sent as the `nxm_slices` capability with digests and numbers only.
package node

import (
	"strings"
	"testing"
)

func TestNxmSlicesCheckAndWire(t *testing.T) {
	d := strings.Repeat("ab", 32)
	good := NxmSlice{ModelSHA256: d, LayerCount: 61, LayerBegin: 0, LayerEnd: 30, DeviceIndex: 0, Format: "nxm"}
	if err := checkNxmSlices(nil); err != nil || nxmSlicesWire(nil) != nil {
		t.Fatal("empty config must be off")
	}
	if err := checkNxmSlices([]NxmSlice{good}); err != nil {
		t.Fatal(err)
	}
	w := nxmSlicesWire([]NxmSlice{good})
	if len(w) != 1 || w[0]["model_sha256"] != d || w[0]["layer_end"] != 30 || w[0]["stage_peer_id"] != nil {
		t.Fatalf("wire %v", w)
	}
	mod := func(f func(*NxmSlice)) []NxmSlice { s := good; f(&s); return []NxmSlice{s} }
	bad := map[string][]NxmSlice{
		"upper digest": mod(func(s *NxmSlice) { s.ModelSHA256 = strings.ToUpper(d) }),
		"short digest": mod(func(s *NxmSlice) { s.ModelSHA256 = "ab" }),
		"no layers":    mod(func(s *NxmSlice) { s.LayerCount = 0 }),
		"too many":     mod(func(s *NxmSlice) { s.LayerCount = 5000; s.LayerEnd = 4500 }),
		"empty range":  mod(func(s *NxmSlice) { s.LayerEnd = 0 }),
		"past end":     mod(func(s *NxmSlice) { s.LayerEnd = 62 }),
		"negative":     mod(func(s *NxmSlice) { s.LayerBegin = -1 }),
		"device":       mod(func(s *NxmSlice) { s.DeviceIndex = 2048 }),
		"format":       mod(func(s *NxmSlice) { s.Format = "pickle" }),
		"peer id":      mod(func(s *NxmSlice) { s.StagePeerID = "a b" }),
		"twice":        {good, good},
	}
	for name, l := range bad {
		if err := checkNxmSlices(l); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	many := make([]NxmSlice, nxmSlicesMax+1)
	for i := range many {
		many[i] = good
		many[i].ModelSHA256 = strings.Repeat("0", 62) + string("0123456789abcdef"[i%16]) + string("0123456789abcdef"[i/16])
	}
	if err := checkNxmSlices(many); err == nil {
		t.Fatal("over the cap accepted")
	}
}
