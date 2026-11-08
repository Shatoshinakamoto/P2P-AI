package node

// Tests for the RAM readings (NODE-SPEC 8.2), driven by spec/vectors.json "meminfo", and for max_ram_util_pct.

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

func TestMeminfoVectors(t *testing.T) {
	b, err := os.ReadFile("../../../spec/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		M struct {
			Linux []struct {
				Name   string `json:"name"`
				Text   string `json:"text"`
				Expect struct {
					Total int64 `json:"total_bytes"`
					Avail int64 `json:"available_bytes"`
				} `json:"expect"`
			} `json:"linux"`
			VMStat []struct {
				Name   string `json:"name"`
				Text   string `json:"text"`
				Expect int64  `json:"expect_available_bytes"`
			} `json:"vm_stat"`
			Reading []struct {
				Name   string `json:"name"`
				Total  int64  `json:"total_bytes"`
				Avail  int64  `json:"available_bytes"`
				Expect struct {
					Pct   float64 `json:"ram_util_pct"`
					Avail int64   `json:"available_bytes"`
				} `json:"expect"`
			} `json:"reading"`
		} `json:"meminfo"`
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.M.Linux) == 0 || len(v.M.VMStat) == 0 || len(v.M.Reading) == 0 {
		t.Fatalf("vectors: %v", err)
	}
	for _, c := range v.M.Linux {
		if tot, av := ParseMeminfo(c.Text); tot != c.Expect.Total || av != c.Expect.Avail {
			t.Errorf("linux %s: got %d %d want %d %d", c.Name, tot, av, c.Expect.Total, c.Expect.Avail)
		}
	}
	for _, c := range v.M.VMStat {
		if got := ParseVMStat(c.Text); got != c.Expect {
			t.Errorf("vm_stat %s: got %d want %d", c.Name, got, c.Expect)
		}
	}
	for _, c := range v.M.Reading {
		if p, a := RAMReading(c.Total, c.Avail); math.Abs(p-c.Expect.Pct) > 1e-9 || a != c.Expect.Avail {
			t.Errorf("reading %s: got %v %d", c.Name, p, a)
		}
	}
}

func TestRAMStatusLiveAndMemFree(t *testing.T) {
	if p, a := ramStatus(16 << 30); !((a == -1 && p == 0) || (a > 0 && p >= 0 && p <= 100)) {
		t.Fatalf("ramStatus %v %d", p, a)
	}
	g := []GPU{{Backend: "cuda", FreeGB: 2}, {Backend: "rocm", FreeGB: 1}, {Backend: "metal", FreeGB: 8}, {Backend: "directml", FreeGB: 4}}
	if got := memFreeBytes(1000, 0, g); got != 1000+3<<30 { // static VRAM values are not counted
		t.Fatalf("memFreeBytes %d", got)
	}
	if got := memFreeBytes(1000, 600, nil); got != 600 { // capped at the reported RAM (memory-limited Ollama)
		t.Fatalf("memFreeBytes cap %d", got)
	}
	if memFreeBytes(-1, 600, g) != -1 {
		t.Fatal("unknown RAM must stay unknown")
	}
}

func TestConfigMaxRAMUtilPct(t *testing.T) {
	base := `{"node_name":"n","gateway_url":"http://127.0.0.1:1","gateway_id":"g","gateway_public_key_hex":"` + strings.Repeat("0", 64) + `"`
	if c, err := ParseConfig([]byte(base + `}`)); err != nil || c.MaxRAMUtilPct != 95 {
		t.Fatal("default", c.MaxRAMUtilPct, err)
	}
	for _, ok := range []string{"100", "1.5", "1"} {
		if _, err := ParseConfig([]byte(base + `,"max_ram_util_pct":` + ok + `}`)); err != nil {
			t.Errorf("max_ram_util_pct %s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"0", "0.5", "101", "-1", `"90"`, "true", "[90]"} {
		if _, err := ParseConfig([]byte(base + `,"max_ram_util_pct":` + bad + `}`)); err == nil {
			t.Errorf("max_ram_util_pct %s accepted", bad)
		}
	}
}
