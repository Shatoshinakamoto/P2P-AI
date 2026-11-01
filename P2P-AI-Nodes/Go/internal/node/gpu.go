package node

// Vendor-neutral GPU detection helpers (NODE-SPEC section 8): NVIDIA (nvidia-smi), AMD (rocm-smi),
// Windows WMI fallback (any vendor), Apple Silicon. Parsers are pure functions so they can be tested with
// mocked tool output. SECURITY: parsers treat tool output as untrusted (CWE-20) and skip malformed rows.

import (
	"math"
	"strconv"
	"strings"
)

// VendorFromText classifies a vendor string: nvidia|amd|intel|apple|other.
func VendorFromText(s string) string {
	t := strings.ToLower(s)
	switch {
	case strings.Contains(t, "nvidia"):
		return "nvidia"
	case strings.Contains(t, "amd"), strings.Contains(t, "advanced micro"), strings.Contains(t, "radeon"), strings.Contains(t, "ati "):
		return "amd"
	case strings.Contains(t, "intel"):
		return "intel"
	case strings.Contains(t, "apple"):
		return "apple"
	}
	return "other"
}

// DefaultBackend is the compute runtime implied by a vendor (cuda|rocm|metal|vulkan).
func DefaultBackend(vendor string) string {
	switch vendor {
	case "nvidia":
		return "cuda"
	case "amd":
		return "rocm"
	case "apple":
		return "metal"
	}
	return "vulkan"
}

// ParseRocmSmi parses `rocm-smi --showproductname --showmeminfo vram --showuse --showtemp --csv` (header-driven).
func ParseRocmSmi(text string) []GPU {
	gpus := []GPU{}
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, strings.TrimSpace(l))
		}
	}
	if len(lines) < 2 {
		return gpus
	}
	head := strings.Split(lines[0], ",")
	col := func(sub string) int {
		for i, h := range head {
			if strings.Contains(strings.ToLower(strings.TrimSpace(h)), sub) {
				return i
			}
		}
		return -1
	}
	cn, ct, cu, cuse, ctemp := col("card series"), col("vram total memory"), col("vram total used"), col("gpu use"), col("temperature")
	if ct < 0 {
		return gpus
	}
	get := func(p []string, i int) (float64, bool) {
		if i < 0 {
			return 0, true
		}
		if i >= len(p) {
			return 0, false
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(p[i]), 64)
		return v, err == nil && !math.IsNaN(v)
	}
	for _, line := range lines[1:] {
		p := strings.Split(line, ",")
		total, ok1 := get(p, ct)
		used, ok2 := get(p, cu)
		use, ok3 := get(p, cuse)
		temp, ok4 := get(p, ctemp)
		if !ok1 || !ok2 || !ok3 || !ok4 || ct >= len(p) {
			continue
		}
		name := "AMD GPU"
		if cn >= 0 && cn < len(p) {
			name = strings.TrimSpace(p[cn])
		}
		tg, ug := total/(1<<30), used/(1<<30)
		gpus = append(gpus, GPU{Index: len(gpus), Vendor: "amd", Model: name, VRAMGB: tg, FreeGB: math.Max(0, tg-ug),
			UtilPct: use, TempC: temp, Backend: "rocm"})
	}
	return gpus
}

// WMIArgs is the fixed PowerShell argv for the Windows video-controller fallback.
var WMIArgs = []string{"-NoProfile", "-NonInteractive", "-Command",
	"Get-CimInstance Win32_VideoController | ForEach-Object { '{0}|{1}|{2}|{3}' -f $_.Name,$_.AdapterRAM,$_.AdapterCompatibility,$_.DriverVersion }"}

// ParseWMI parses 'name|adapter_ram_bytes|vendor|driver'. WMI AdapterRAM is 32-bit (<=4 GiB): it under-reports
// large cards (conservative for tiering); use the config hardware override for exact VRAM.
func ParseWMI(text string) []GPU {
	gpus := []GPU{}
	for _, line := range strings.Split(text, "\n") {
		p := strings.Split(strings.TrimSpace(line), "|")
		if len(p) < 4 || strings.TrimSpace(p[0]) == "" {
			continue
		}
		n := strings.ToLower(p[0])
		if strings.Contains(n, "basic display") || strings.Contains(n, "remote display") || strings.Contains(n, "virtual") {
			continue
		}
		ram, _ := strconv.ParseFloat(strings.TrimSpace(p[1]), 64)
		gb := ram / (1 << 30)
		gpus = append(gpus, GPU{Index: len(gpus), Vendor: VendorFromText(p[2] + " " + p[0]), Model: strings.TrimSpace(p[0]),
			VRAMGB: gb, FreeGB: gb, Backend: "directml", Driver: strings.TrimSpace(p[3])})
	}
	return gpus
}

// AppleGPU reports Apple Silicon unified memory (~75% of RAM is GPU-addressable; an estimate).
func AppleGPU(goos, goarch string, ramGB float64) []GPU {
	if goos != "darwin" || goarch != "arm64" {
		return []GPU{}
	}
	v := math.Round(ramGB*0.75*100) / 100
	return []GPU{{Index: 0, Vendor: "apple", Model: "Apple Silicon GPU", VRAMGB: v, FreeGB: v, Backend: "metal"}}
}
