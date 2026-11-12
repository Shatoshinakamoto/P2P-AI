package composebroker

// plan.go -- turns a compose document into a fixed plan of Docker Engine API objects (docs/features/compose-broker.md,
// section 2).
//
// Purpose: the broker never hands a compose file to `docker compose`. It checks the document again with the
// gateway's allow-list (sanitizeCompose in policy.go: the node does not trust the gateway's check) and then builds
// every container, network and volume itself from the few fields the allow-list keeps. A setting the plan does not
// name cannot reach the engine, whatever the document says.
//
// Inputs / trust boundary: doc is the "compose" object of a gateway-signed compose_up_test command. The signature
// proves who sent it, not that it is safe: a model or a stranger wrote the file. Outputs: a Plan (pure data) or an
// Error with a fixed code and message.
//
// SECURITY controls:
//   - Deny by default twice: the allow-list (policy.go) and then this file, which maps only known fields
//     (CWE-284, NIST AC-3, CM-7; CIS Docker 5.3, 5.4, 5.5, 5.9, 5.25, 5.31).
//   - Images only from registries on the volunteer's list, never an address, a port or localhost (CWE-918), always
//     by name, digest pin kept (SLSA; the runner pulls and then runs by image ID).
//   - Budgets for services, memory, CPU, volumes (CWE-400, CWE-770).
//   - Values of the node's environment are never filled in: the allow-list escaped every "$", and unescapeAll only
//     turns "$$" back into a literal "$" (CWE-526).
//
// Dependencies: Go standard library only.

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Limits are the volunteer's bounds for one test (cmd/p2pcompose reads them from the environment).
type Limits struct {
	MaxServices   int     // services in one test, 1-16 (default 5)
	MemoryBudget  int64   // bytes of memory of all services together
	CPUBudget     float64 // CPUs of all services together
	DiskBudget    int64   // bytes all containers may write to their own layers (checked while the test runs)
	ImageBudget   int64   // bytes of all images of one test
	TmpfsBytes    int64   // size of every volume and in-memory mount (all are tmpfs)
	MaxTimeout    time.Duration
	LogBytes      int // bytes of log kept per service (the end of it)
	OutputBytes   int // bytes of check output kept (the start of it)
	MaxVolumes    int // volumes and in-memory mounts of one test
	KeepImages    bool
	Registries    []string // lower-case registry names, for example docker.io
	StopTimeoutS  int      // the longest stop_grace_period honoured
	PollInterval  time.Duration
	DiskCheckEach time.Duration
}

// DefaultLimits are the values cmd/p2pcompose uses when the environment names none.
func DefaultLimits() Limits {
	return Limits{MaxServices: 5, MemoryBudget: 4 << 30, CPUBudget: 4, DiskBudget: 2 << 30, ImageBudget: 4 << 30,
		TmpfsBytes: 64 << 20, MaxTimeout: 600 * time.Second, LogBytes: 16 << 10, OutputBytes: 32 << 10, MaxVolumes: 32,
		Registries: []string{"docker.io", "ghcr.io", "quay.io", "registry.access.redhat.com"}, StopTimeoutS: 10,
		PollInterval: 500 * time.Millisecond, DiskCheckEach: 5 * time.Second}
}

// Error is a refusal or failure with a fixed code and a fixed message; it never repeats the document (CWE-209).
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Reason  string `json:"reason,omitempty"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func refuse(reason, msg string) *Error { return &Error{Code: "refused", Message: msg, Reason: reason} }

// ImageRef is a parsed image reference.
type ImageRef struct {
	Registry string // docker.io, ghcr.io, ...
	Path     string // library/busybox, org/app
	Tag      string // may be empty when Digest is set
	Digest   string // sha256:<64 hex> or empty
}

// Repo is the full repository name: registry/path.
func (r ImageRef) Repo() string { return r.Registry + "/" + r.Path }

// String is the reference the runner pulls: by digest when pinned, else by tag.
func (r ImageRef) String() string {
	if r.Digest != "" {
		return r.Repo() + "@" + r.Digest
	}
	return r.Repo() + ":" + r.Tag
}

var (
	refComponentRe = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)
	refTagRe       = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	refDigestRe    = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	registryRe     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	ipLikeRe       = regexp.MustCompile(`^[0-9.]+$`)
)

// ParseImageRef parses a Docker image reference the way the engine does (a first part with "." or ":" or
// "localhost" is a registry; else docker.io, and a one-part name is in library/).
//
// SECURITY: a registry with a port, "localhost", an IP address or a name that is not a plain DNS name is refused,
// so an image name can never make the volunteer's engine connect to the LAN or the host (CWE-918). Path parts must
// be lower case, as the engine requires, so the name compared with the allow-list is the name pulled.
func ParseImageRef(s string) (ImageRef, bool) {
	var r ImageRef
	if len(s) > 300 || s == "" {
		return r, false
	}
	name := s
	if at := strings.IndexByte(name, '@'); at >= 0 {
		r.Digest, name = name[at+1:], name[:at]
		if !refDigestRe.MatchString(r.Digest) {
			return r, false
		}
	}
	// A tag follows the last ":" after the last "/" (a ":" before it would be a registry port).
	if colon := strings.LastIndexByte(name, ':'); colon > strings.LastIndexByte(name, '/') {
		r.Tag, name = name[colon+1:], name[:colon]
		if !refTagRe.MatchString(r.Tag) {
			return r, false
		}
	}
	parts := strings.Split(name, "/")
	if len(parts) > 1 && (strings.ContainsAny(parts[0], ".:") || parts[0] == "localhost") {
		r.Registry, parts = parts[0], parts[1:]
	} else {
		r.Registry = "docker.io"
	}
	if r.Registry == "index.docker.io" || r.Registry == "registry-1.docker.io" {
		r.Registry = "docker.io"
	}
	if strings.Contains(r.Registry, ":") || r.Registry == "localhost" || ipLikeRe.MatchString(r.Registry) ||
		!registryRe.MatchString(r.Registry) {
		return r, false
	}
	if r.Registry == "docker.io" && len(parts) == 1 {
		parts = []string{"library", parts[0]}
	}
	if len(parts) == 0 || len(parts) > 8 {
		return r, false
	}
	for _, p := range parts {
		if !refComponentRe.MatchString(p) {
			return r, false
		}
	}
	r.Path = strings.Join(parts, "/")
	if r.Tag == "" && r.Digest == "" {
		r.Tag = "latest"
	}
	return r, true
}

// Health is a container health check in Engine API form.
type Health struct {
	Test          []string
	Interval      time.Duration
	Timeout       time.Duration
	StartPeriod   time.Duration
	StartInterval time.Duration
	Retries       int
}

// Dep is one depends_on entry.
type Dep struct {
	Service   string
	Condition string // service_started | service_healthy | service_completed_successfully
}

// Mount is one mount of a service: a test volume (Source = logical volume name) or an in-memory mount.
type Mount struct {
	Type     string // volume | tmpfs
	Source   string // logical name of a test volume (type volume)
	Target   string
	ReadOnly bool
}

// ServicePlan is everything the runner sends to the engine for one service.
type ServicePlan struct {
	Name        string
	Ref         ImageRef
	Platform    string
	Cmd         []string
	CmdSet      bool
	Entrypoint  []string
	EntrySet    bool
	Env         []string
	WorkingDir  string
	User        string
	Hostname    string
	StopSignal  string
	StopTimeout int
	ReadOnly    bool
	Init        bool
	Tty         bool
	Health      *Health
	DependsOn   []Dep
	NetworkMode string   // "" (use Networks), "none", or "service:NAME"
	Networks    []string // logical network names
	Mounts      []Mount
	Tmpfs       []string // in-memory mounts by path
	Memory      int64
	NanoCPUs    int64
	Pids        int64
}

// Plan is a whole test: services in start order, logical network and volume names, and what was skipped.
type Plan struct {
	Services []*ServicePlan
	Networks []string
	Volumes  []string
	Skipped  []string // services with profiles (compose starts them only on request)
	Findings []Map    // the allow-list's findings of the second check
}

// unescapeAll turns compose's "$$" back into "$" in every string: the engine fills in nothing, so the plan holds
// the literal text the file meant.
func unescapeAll(v any) any {
	switch x := v.(type) {
	case string:
		return strings.ReplaceAll(x, "$$", "$")
	case []any:
		for i := range x {
			x[i] = unescapeAll(x[i])
		}
	case Map:
		for k := range x {
			x[k] = unescapeAll(x[k])
		}
	}
	return v
}

// strList returns v as a list of strings (the allow-list already checked the shape).
func strList(v any) []string {
	l, _ := v.([]any)
	out := make([]string, 0, len(l))
	for _, x := range l {
		if s, isStr := x.(string); isStr {
			out = append(out, s)
		}
	}
	return out
}

// SplitArgs splits a command line the way compose does for a string `command` or `entrypoint`: on spaces, with
// single quotes, double quotes and backslash escapes. ok is false for an unbalanced quote.
// SECURITY: the result is an argument list for the engine, never a shell line; nothing here runs a shell.
func SplitArgs(s string) ([]string, bool) {
	var out []string
	var cur strings.Builder
	inWord, quote := false, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case quote == '"':
			switch {
			case c == '"':
				quote = 0
			case c == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`", s[i+1]) >= 0:
				i++
				cur.WriteByte(s[i])
			default:
				cur.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, inWord = c, true
		case c == '\\':
			if i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
			}
			inWord = true
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out, true
}

// argsOf reads a command or entrypoint value: a string (split) or a list.
func argsOf(v any) ([]string, bool) {
	if s, isStr := v.(string); isStr {
		if s == "" {
			return []string{""}, true // compose: an empty string clears the image's value
		}
		return SplitArgs(s)
	}
	if l, isList := v.([]any); isList {
		return strList(l), true
	}
	return nil, false
}

// healthOf converts a compose healthcheck (already checked by the allow-list) to Engine form.
func healthOf(h Map) (*Health, bool) {
	out := &Health{}
	if d, _ := h["disable"].(bool); d {
		out.Test = []string{"NONE"}
		return out, true
	}
	switch t := h["test"].(type) {
	case string:
		out.Test = []string{"CMD-SHELL", t}
	case []any:
		out.Test = strList(t)
		if len(out.Test) == 0 || (out.Test[0] != "CMD" && out.Test[0] != "CMD-SHELL" && out.Test[0] != "NONE") {
			return nil, false
		}
	case nil:
		return nil, false
	}
	for key, dst := range map[string]*time.Duration{"interval": &out.Interval, "timeout": &out.Timeout,
		"start_period": &out.StartPeriod, "start_interval": &out.StartInterval} {
		if s, _ := h[key].(string); s != "" {
			d, err := time.ParseDuration(s)
			if err != nil || d < time.Millisecond || d > 10*time.Minute {
				return nil, false
			}
			*dst = d
		}
	}
	if n, isNum := composeNumber(h["retries"]); isNum {
		out.Retries = int(n)
	}
	return out, true
}

// BuildPlan checks doc with the allow-list and the volunteer's limits and returns the plan.
//
// SECURITY: see the file header. Every field of the plan comes from the allow-list's output, never from doc.
func BuildPlan(doc Map, lim Limits) (*Plan, *Error) {
	safe, f, verdict := sanitizeCompose(doc)
	if verdict == "refused" || safe == nil {
		return nil, refuse("policy", "nothing in the compose document can be tested (see compose_check)")
	}
	unescapeAll(safe)
	services, _ := safe["services"].(Map)
	p := &Plan{Findings: f.list}
	names := make([]string, 0, len(services))
	for n := range services {
		names = append(names, n)
	}
	sort.Strings(names)
	byName := map[string]*ServicePlan{}
	var memTotal int64
	var cpuTotal float64
	mounts := 0
	usedNets, usedVols := map[string]bool{}, map[string]bool{}
	for _, name := range names {
		spec := services[name].(Map)
		if len(strList(spec["profiles"])) > 0 {
			p.Skipped = append(p.Skipped, name)
			continue
		}
		img, _ := spec["image"].(string)
		ref, ok := ParseImageRef(img)
		if !ok {
			return nil, refuse("image_name", "an image name is not a plain registry/name:tag or name@sha256:... reference")
		}
		if !contains(lim.Registries, ref.Registry) {
			return nil, refuse("registry", "an image comes from a registry that this volunteer does not allow")
		}
		s := &ServicePlan{Name: name, Ref: ref}
		s.Platform, _ = spec["platform"].(string)
		if v, has := spec["command"]; has {
			if s.Cmd, ok = argsOf(v); !ok {
				return nil, refuse("command", "a command has an unbalanced quote")
			}
			s.CmdSet = true
		}
		if v, has := spec["entrypoint"]; has {
			if s.Entrypoint, ok = argsOf(v); !ok {
				return nil, refuse("command", "an entrypoint has an unbalanced quote")
			}
			s.EntrySet = true
		}
		if env, isMap := spec["environment"].(Map); isMap {
			for k, v := range env {
				val, _ := v.(string)
				s.Env = append(s.Env, k+"="+val)
			}
			sort.Strings(s.Env)
		}
		s.WorkingDir, _ = spec["working_dir"].(string)
		s.User, _ = spec["user"].(string)
		s.Hostname, _ = spec["hostname"].(string)
		s.StopSignal, _ = spec["stop_signal"].(string)
		if g, _ := spec["stop_grace_period"].(string); g != "" {
			if d, err := time.ParseDuration(g); err == nil {
				s.StopTimeout = int(math.Min(d.Seconds(), float64(lim.StopTimeoutS)))
			}
		} else {
			s.StopTimeout = lim.StopTimeoutS
		}
		s.ReadOnly, _ = spec["read_only"].(bool)
		s.Init, _ = spec["init"].(bool)
		s.Tty, _ = spec["tty"].(bool)
		if h, isMap := spec["healthcheck"].(Map); isMap {
			if s.Health, ok = healthOf(h); !ok {
				return nil, refuse("healthcheck", "a healthcheck test must start with CMD, CMD-SHELL or NONE")
			}
		}
		switch d := spec["depends_on"].(type) {
		case []any:
			for _, x := range strList(d) {
				s.DependsOn = append(s.DependsOn, Dep{Service: x, Condition: "service_started"})
			}
		case Map:
			for _, dep := range sortedKeys(d) {
				c, _ := d[dep].(Map)["condition"].(string)
				s.DependsOn = append(s.DependsOn, Dep{Service: dep, Condition: c})
			}
		}
		if mode, _ := spec["network_mode"].(string); mode != "" {
			s.NetworkMode = mode
			if dep, isSvc := strings.CutPrefix(mode, "service:"); isSvc {
				s.DependsOn = append(s.DependsOn, Dep{Service: dep, Condition: "service_started"})
			}
		} else {
			s.Networks = strList(spec["networks"])
			if len(s.Networks) == 0 {
				s.Networks = []string{"default"}
			}
			for _, n := range s.Networks {
				usedNets[n] = true
			}
		}
		anon := 0
		vols, _ := spec["volumes"].([]any)
		for _, m := range vols {
			mm, _ := m.(Map)
			typ, _ := mm["type"].(string)
			target, _ := mm["target"].(string)
			src, _ := mm["source"].(string)
			ro, _ := mm["read_only"].(bool)
			switch {
			case typ == "tmpfs":
				s.Mounts = append(s.Mounts, Mount{Type: "tmpfs", Target: target})
			case src == "":
				// SECURITY: an anonymous volume would be a disk volume the engine makes by itself; it becomes a
				// test volume of this plan (in memory, removed afterwards) instead.
				anon++
				src = "anon-" + name + "-" + itoa(anon)
				fallthrough
			default:
				s.Mounts = append(s.Mounts, Mount{Type: "volume", Source: src, Target: target, ReadOnly: ro})
				usedVols[src] = true
			}
			mounts++
		}
		s.Tmpfs = strList(spec["tmpfs"])
		mounts += len(s.Tmpfs)
		mem, _ := composeNumber(spec["mem_limit"])
		cpus, _ := composeNumber(spec["cpus"])
		pids, _ := composeNumber(spec["pids_limit"])
		s.Memory, s.NanoCPUs, s.Pids = int64(mem), int64(math.Round(cpus*1e9)), int64(pids)
		memTotal += s.Memory
		cpuTotal += cpus
		byName[name] = s
	}
	if len(byName) == 0 {
		return nil, refuse("profiles", "every service has a profile; nothing would start")
	}
	if len(byName) > lim.MaxServices {
		return nil, refuse("services", "the test has more services than this volunteer allows")
	}
	if memTotal > lim.MemoryBudget {
		return nil, refuse("memory", "the services' memory limits add up to more than this volunteer allows")
	}
	if cpuTotal > lim.CPUBudget+1e-9 {
		return nil, refuse("cpu", "the services' CPU limits add up to more than this volunteer allows")
	}
	if mounts > lim.MaxVolumes {
		return nil, refuse("volumes", "the test has more volumes and in-memory mounts than this volunteer allows")
	}
	for _, s := range byName {
		for _, d := range s.DependsOn {
			if byName[d.Service] == nil {
				return nil, refuse("profiles", "a service depends on a service with a profile, which does not start")
			}
		}
	}
	order, ok := startOrder(byName)
	if !ok {
		return nil, refuse("depends_on", "the services depend on each other in a circle")
	}
	p.Services = order
	for n := range usedNets {
		p.Networks = append(p.Networks, n)
	}
	for v := range usedVols {
		p.Volumes = append(p.Volumes, v)
	}
	sort.Strings(p.Networks)
	sort.Strings(p.Volumes)
	return p, nil
}

// startOrder sorts services so every service comes after the ones it depends on (stable by name); ok is false
// for a cycle.
func startOrder(byName map[string]*ServicePlan) ([]*ServicePlan, bool) {
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	state := map[string]int{} // 0 new, 1 visiting, 2 done
	var out []*ServicePlan
	var visit func(string) bool
	visit = func(n string) bool {
		switch state[n] {
		case 1:
			return false
		case 2:
			return true
		}
		state[n] = 1
		for _, d := range byName[n].DependsOn {
			if !visit(d.Service) {
				return false
			}
		}
		state[n] = 2
		out = append(out, byName[n])
		return true
	}
	for _, n := range names {
		if !visit(n) {
			return nil, false
		}
	}
	return out, true
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
