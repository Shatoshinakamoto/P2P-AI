package node

// Hardware-aware model selection (NODE-SPEC section 5) and hardware detection (section 8).

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type CatalogModel struct {
	Name    string  `json:"name"`
	ParamsB float64 `json:"params_b"`
	SizeGB  float64 `json:"size_gb"`
}

type GPU struct {
	Index   int     `json:"index"`
	Vendor  string  `json:"vendor"`
	Model   string  `json:"model"`
	VRAMGB  float64 `json:"vram_gb"`
	FreeGB  float64 `json:"vram_free_gb"`
	UtilPct float64 `json:"util_pct"`
	TempC   float64 `json:"temp_c"`
	Backend string  `json:"backend"`
	Driver  string  `json:"driver,omitempty"`
}

type Hardware struct {
	CPUCores int     `json:"cpu_cores"`
	RAMGB    float64 `json:"ram_gb"`
	GPUs     []GPU   `json:"gpus"`
}

var DefaultCatalog = []CatalogModel{
	{"llama3.2:1b", 1.2, 1.3}, {"llama3.2:3b", 3.2, 2.0}, {"qwen2.5:7b", 7.6, 4.7}, {"llama3.1:8b", 8.0, 4.9},
	{"qwen2.5:14b", 14.8, 9.0}, {"qwen2.5:32b", 32.8, 20.0}, {"llama3.1:70b", 70.6, 40.0},
}

func SelectModels(hw Hardware, catalog []CatalogModel, maxModels int) []string {
	capN := min(maxModels, HardMaxModel)
	out := []string{}
	if capN <= 0 {
		return out
	}
	gpu := 0.0
	for _, g := range hw.GPUs {
		gpu = max(gpu, g.VRAMGB)
	}
	budget, limit := hw.RAMGB*0.5, 14.0
	if gpu > 0 {
		budget, limit = gpu*0.9, 1e18
	}
	var c []CatalogModel
	for _, m := range catalog {
		if m.SizeGB <= budget && m.ParamsB <= limit {
			c = append(c, m)
		}
	}
	sort.SliceStable(c, func(i, j int) bool {
		if c[i].ParamsB != c[j].ParamsB {
			return c[i].ParamsB > c[j].ParamsB
		}
		return c[i].Name < c[j].Name
	})
	if len(c) == 0 {
		return out
	}
	out = append(out, c[0].Name)
	if capN >= 2 {
		rem := budget - c[0].SizeGB
		for _, m := range c[1:] {
			if m.SizeGB <= rem && m.ParamsB <= 4.0 {
				out = append(out, m.Name)
				break
			}
		}
	}
	return out
}

func ParseNvidiaSmi(text string) []GPU {
	gpus := []GPU{}
	for _, line := range strings.Split(text, "\n") {
		p := strings.Split(strings.TrimSpace(line), ",")
		if len(p) < 5 {
			continue
		}
		var n [4]float64
		ok := true
		for i := 0; i < 4; i++ {
			v, err := strconv.ParseFloat(strings.TrimSpace(p[i+1]), 64)
			if err != nil {
				ok = false
				break
			}
			n[i] = v
		}
		if !ok {
			continue
		}
		gpus = append(gpus, GPU{Index: len(gpus), Vendor: "nvidia", Model: strings.TrimSpace(p[0]), VRAMGB: n[0] / 1024,
			FreeGB: n[1] / 1024, UtilPct: n[2], TempC: n[3], Backend: "cuda"})
	}
	return gpus
}

func QueryGPUs() []GPU {
	gpus := ParseNvidiaSmi(runTool("nvidia-smi", "--query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu", "--format=csv,noheader,nounits"))
	gpus = append(gpus, ParseRocmSmi(runTool("rocm-smi", "--showproductname", "--showmeminfo", "vram", "--showuse", "--showtemp", "--csv"))...)
	for i := range gpus {
		gpus[i].Index = i
	}
	return gpus
}

// runTool runs a fixed argv with a 5 s timeout and no shell (CWE-78 / CWE-400); failure yields "".
func runTool(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func DetectHardware(c HardwareConfig) Hardware {
	hw := Hardware{CPUCores: c.CPUCores, RAMGB: c.RAMGB, GPUs: []GPU{}}
	if len(c.GPUs) > 0 {
		for i, g := range c.GPUs {
			hw.GPUs = append(hw.GPUs, GPU{Index: i, Vendor: g.Vendor, Model: g.Model, VRAMGB: g.VRAMGB, FreeGB: g.VRAMGB, Backend: DefaultBackend(g.Vendor)})
		}
	}
	if hw.CPUCores <= 0 {
		hw.CPUCores = runtime.NumCPU()
	}
	if hw.RAMGB <= 0 {
		hw.RAMGB = totalRAMGB()
	}
	if len(c.GPUs) == 0 && os.Getenv("P2P_NODE_GPU_PROBE") != "0" { // =0 disables probing (CI / CPU-only)
		hw.GPUs = QueryGPUs()
		if len(hw.GPUs) == 0 && runtime.GOOS == "windows" {
			hw.GPUs = ParseWMI(runTool("powershell", WMIArgs...))
		}
		if len(hw.GPUs) == 0 {
			hw.GPUs = AppleGPU(runtime.GOOS, runtime.GOARCH, hw.RAMGB)
		}
	}
	return hw
}
