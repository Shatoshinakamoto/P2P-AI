// compose_policy.go -- the allow-list that decides what a Docker compose file may contain before it is tested on a
// volunteer's node (design: docs/features/node-net-compose-desktop-design.md, part B; guide:
// docs/features/compose-lab.md; the list itself: docs/files/compose-allowlist.md).
//
// Purpose: whoever can hand a compose file to a Docker engine can mount the host's disk, take the Docker socket,
// join the host's network or publish ports on the LAN. sanitizeCompose turns a parsed compose document into a safe
// one and reports every change, so a person or a model sees what was taken out and why, and so that only the safe
// document can ever be run.
//
// How it works: an ALLOW-LIST, not a search for dangerous words. For the document, for every service, volume and
// network, only the keys named in this file are copied to the output, each through a function that checks its
// shape. Everything else is dropped and reported. A compose feature this file does not know is therefore refused
// until someone reviews it. Hardening (cap_drop ALL, no-new-privileges, limits, restart "no", isolated networks) is
// always written, whatever the file said.
//
// Inputs / trust boundary: doc is untrusted (written by a model or a client, read from a project file) and already
// decoded from YAML or JSON into maps, lists and scalars. Output: a new document built from scratch (no value is
// shared with the input except checked strings and numbers) and a list of findings. The output is meant to be
// written as JSON and given to `docker compose -f`; only it may be run, never the original text, so a difference
// between our YAML reader and compose's reader can lose a feature but cannot smuggle one in.
//
// SECURITY controls:
//   - Deny by default for every key (CWE-284, CWE-250; NIST AC-3, AC-6, CM-7; CIS Docker 5.3, 5.4, 5.5, 5.9, 5.31).
//   - No host path ever reaches the output: bind mounts, the Docker socket, env_file, file-based secrets and configs,
//     extends, volumes_from and volume drivers are dropped (CWE-22, CWE-552).
//   - No route out: every network becomes `internal: true`, ports are never published, host and external networks
//     are dropped (NIST SC-7, CWE-918).
//   - No value of the node's environment: `${VAR}` and `$VAR` are escaped, and environment entries without a value
//     (which compose fills from the host) are dropped (CWE-200, CWE-526).
//   - Bounded: at most composeMaxServices services, composeMaxFindings findings, clamped memory, CPU and process
//     limits (CWE-400, CWE-770).
//   - Findings carry key names and fixed reasons, never the file's values, so a secret written into a compose file
//     is not copied into findings or logs (CWE-532).
//
// This file is pure (no I/O, no globals written) so the node's compose broker can apply the same rules again
// before it runs anything: the node must not trust the gateway's copy of the check. The broker keeps a copy of this
// file (P2P-AI-Nodes/Go/internal/composebroker/policy.go) that differs only in its package line; a test there fails
// when the two drift apart. Checking a sanitized document again gives verdict "safe" and the same document.
//
// Dependencies: Go standard library only.
package composebroker

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	composeMaxServices = 16  // services in one file
	composeMaxFindings = 100 // findings reported
	composeMaxList     = 64  // entries of a list setting (environment, volumes, expose, ...)
	composeMaxString   = 4096

	composeMemDefault  = 512 << 20 // bytes of memory a service gets when the file names none
	composeMemMax      = 2 << 30
	composeCPUDefault  = 1.0
	composeCPUMax      = 2.0
	composePidsDefault = 256
	composePidsMax     = 512
)

var (
	composeNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$`)
	// composeVolRe is a volume name: at least two characters, as Docker requires, so that a one-letter name can
	// never be read as a Windows drive letter ("c:/data").
	composeVolRe   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{1,62}$`)
	composeImageRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@-]{0,299}$`)
	composeEnvRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	composePortRe  = regexp.MustCompile(`^\d{1,5}(-\d{1,5})?(/(tcp|udp))?$`)
	composeTimeRe  = regexp.MustCompile(`^(\d{1,6}(us|ms|s|m|h))+$`)
	composePathRe  = regexp.MustCompile(`^/[^\x00-\x1f:]{0,255}$`)
	composeUserRe  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,63})?$`)
	composeMemRe   = regexp.MustCompile(`^(\d{1,12})([bkmg])?b?$`)
)

// composeWhy gives the fixed reason for the keys people most often write. Any other key gets composeWhyDefault.
var composeWhy = map[string]string{
	"privileged":          "gives the container full control of the node",
	"cap_add":             "raises the container's privileges on the node",
	"devices":             "gives the container a device of the node",
	"device_cgroup_rules": "gives the container devices of the node",
	"security_opt":        "can switch off the node's container confinement; no-new-privileges is always set instead",
	"sysctls":             "changes kernel settings of the node",
	"runtime":             "chooses another container runtime on the node",
	"gpus":                "gives the container a device of the node",
	"pid":                 "shares a namespace of the node",
	"ipc":                 "shares a namespace of the node",
	"uts":                 "shares a namespace of the node",
	"userns_mode":         "shares a namespace of the node",
	"cgroup":              "shares a namespace of the node",
	"cgroup_parent":       "places the container outside its limits",
	"ports":               "would publish a port on the node and its network; services reach each other by name, use expose",
	"extra_hosts":         "can point a name at the node or its network",
	"dns":                 "can use a name server of the node's network",
	"dns_search":          "can use a name server of the node's network",
	"dns_opt":             "can use a name server of the node's network",
	"links":               "can attach to containers outside this file",
	"external_links":      "attaches to containers outside this file",
	"mac_address":         "is not needed on an isolated test network",
	"env_file":            "reads a file of the node",
	"secrets":             "reads a file of the node",
	"configs":             "reads a file of the node",
	"extends":             "reads another file of the node",
	"volumes_from":        "takes the volumes of another container",
	"build":               "building an image runs arbitrary code in the node's engine; not supported yet, use an image",
	"container_name":      "a fixed name can collide with the node's own containers",
	"logging":             "can send logs to another machine",
	"labels":              "labels can steer other software on the node",
	"deploy":              "limits are set by the test runner",
	"ulimits":             "limits are set by the test runner",
	"include":             "reads another file of the node",
	"name":                "the project name is set by the test runner",
}

const composeWhyDefault = "not on the list of settings a test stack may use"

// composeFindings collects findings up to composeMaxFindings and remembers whether something was taken out.
type composeFindings struct {
	list      []Map
	truncated bool
	changed   bool // a removal or a change (notes and added hardening do not count)
}

// add records one finding. action is "removed", "changed" or "note". SECURITY: service and key are names the caller
// validated or fixed strings; why is a fixed text. No value of the file is ever stored here (CWE-532).
func (f *composeFindings) add(service, key, action, why string) {
	if action != "note" {
		f.changed = true
	}
	if len(f.list) >= composeMaxFindings {
		f.truncated = true
		return
	}
	m := Map{"key": key, "action": action, "why": why}
	if service != "" {
		m["service"] = service
	}
	f.list = append(f.list, m)
}

// composeKey returns a key for a finding: the key itself when it is a short plain word, else "?" (keys are
// untrusted text too).
func composeKey(k string) string {
	if len(k) > 40 || !composeEnvRe.MatchString(strings.ReplaceAll(k, "-", "_")) {
		return "?"
	}
	return k
}

// sortedKeys returns the keys of m in order, so findings and output are stable.
func sortedKeys(m Map) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// composeString returns v as a checked string: a string of at most composeMaxString bytes without NUL.
func composeString(v any) (string, bool) {
	s, isStr := v.(string)
	if !isStr || len(s) > composeMaxString || strings.IndexByte(s, 0) >= 0 {
		return "", false
	}
	return s, true
}

// composeNumber returns v as a number (YAML gives int or float64, JSON float64).
func composeNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	}
	return 0, false
}

// composeScalar returns a scalar as text (compose accepts numbers and booleans where it wants strings).
func composeScalar(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return composeString(x)
	case bool:
		return strconv.FormatBool(x), true
	}
	if n, isNum := composeNumber(v); isNum {
		return strconv.FormatFloat(n, 'f', -1, 64), true
	}
	return "", false
}

// composeStringOrList accepts a string or a list of scalars (command, entrypoint, healthcheck test) and returns it
// in the same form; ok is false for any other shape.
func composeStringOrList(v any) (any, bool) {
	if s, isStr := composeString(v); isStr {
		return s, true
	}
	list, isList := v.([]any)
	if !isList || len(list) > composeMaxList {
		return nil, false
	}
	out := make([]any, 0, len(list))
	for _, x := range list {
		s, isScalar := composeScalar(x)
		if !isScalar {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// escapeDollar makes s literal for compose: "$$" stays, every other "$" becomes "$$". had reports a "$" that
// compose would have filled in from the environment.
func escapeDollar(s string) (out string, had bool) {
	if !strings.Contains(s, "$") {
		return s, false
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '$' {
			b.WriteByte(s[i])
			continue
		}
		b.WriteString("$$")
		if i+1 < len(s) && s[i+1] == '$' {
			i++ // already escaped in the file
		} else {
			had = true
		}
	}
	return b.String(), had
}

// escapeAll escapes "$" in every string of v (maps, lists, strings) and reports whether a variable was found.
func escapeAll(v any, had *bool) any {
	switch x := v.(type) {
	case string:
		s, h := escapeDollar(x)
		*had = *had || h
		return s
	case []any:
		for i := range x {
			x[i] = escapeAll(x[i], had)
		}
	case Map:
		for k := range x {
			x[k] = escapeAll(x[k], had)
		}
	}
	return v
}

// composeMemBytes reads a memory size ("512m", "1g", "2048k", a number of bytes).
func composeMemBytes(v any) (int64, bool) {
	if n, isNum := composeNumber(v); isNum {
		return int64(n), n >= 0 && n < 1<<50
	}
	s, _ := v.(string)
	m := composeMemRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return 0, false
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	switch m[2] {
	case "k":
		n <<= 10
	case "m":
		n <<= 20
	case "g":
		n <<= 30
	}
	return n, true
}

// sanitizeCompose applies the allow-list to a parsed compose document.
//
// Parameters: doc, the decoded document (a map with string keys; lists as []any; scalars).
// Returns: the safe document (nil when verdict is "refused"), the findings, and the verdict: "safe" (only hardening
// was added), "changed" (something was removed or changed) or "refused" (nothing runnable is left).
//
// SECURITY: see the file header. The output is built key by key from checked values; nothing is copied wholesale.
func sanitizeCompose(doc Map) (Map, *composeFindings, string) {
	f := &composeFindings{}
	services, isMap := doc["services"].(Map)
	if !isMap || len(services) == 0 {
		f.add("", "services", "removed", "the file has no services to test")
		return nil, f, "refused"
	}
	if len(services) > composeMaxServices {
		f.add("", "services", "removed", "more than "+itoa(composeMaxServices)+" services; a test stack must be smaller")
		return nil, f, "refused"
	}
	// Top level: only services, volumes and networks are read.
	for _, k := range sortedKeys(doc) {
		switch {
		case k == "services" || k == "volumes" || k == "networks" || k == "version" || strings.HasPrefix(k, "x-"):
		default:
			why := composeWhy[k]
			if why == "" {
				why = composeWhyDefault
			}
			if k == "secrets" || k == "configs" {
				why = "reads a file of the node"
			}
			f.add("", composeKey(k), "removed", why)
		}
	}
	// Networks: every declared network becomes an isolated one; "default" always exists.
	networks := Map{"default": Map{"internal": true}}
	if declared, isMap := doc["networks"].(Map); isMap {
		for _, name := range sortedKeys(declared) {
			if !composeNameRe.MatchString(name) {
				f.add("", "networks", "removed", "a network name is not a plain name")
				continue
			}
			spec, _ := declared[name].(Map)
			for _, k := range sortedKeys(spec) {
				if k == "internal" {
					continue
				}
				why := "test networks are plain isolated bridges"
				if k == "external" {
					why = "an existing network of the node is replaced by an isolated test network"
				}
				f.add("", "networks."+composeKey(k), "removed", why)
			}
			networks[name] = Map{"internal": true}
		}
	}
	// Volumes: every declared volume becomes a fresh, empty, local volume.
	volumes := Map{}
	if declared, isMap := doc["volumes"].(Map); isMap {
		for _, name := range sortedKeys(declared) {
			if !composeVolRe.MatchString(name) {
				f.add("", "volumes", "removed", "a volume name is not a plain name")
				continue
			}
			spec, _ := declared[name].(Map)
			for _, k := range sortedKeys(spec) {
				why := "can mount a path of the node or of its network; test volumes are empty and local"
				if k == "external" {
					why = "an existing volume of the node is replaced by an empty test volume"
				}
				f.add("", "volumes."+composeKey(k), "removed", why)
			}
			volumes[name] = Map{}
		}
	}
	// Services, in two passes: first which survive (a service needs an image), then their settings, so that
	// depends_on and network_mode only name services that exist in the output.
	kept := map[string]bool{}
	for _, name := range sortedKeys(services) {
		spec, isMap := services[name].(Map)
		switch {
		case !composeNameRe.MatchString(name):
			f.add("", "services", "removed", "a service name is not a plain name")
		case !isMap:
			f.add(name, "service", "removed", "the service is not a list of settings")
		default:
			img, isStr := spec["image"].(string)
			switch {
			case isStr && composeImageRe.MatchString(img):
				kept[name] = true
			case isStr && strings.Contains(img, "$"):
				f.add(name, "image", "removed", "the image name uses a variable, which is not filled in on the test node; the service cannot be tested")
			case spec["build"] != nil:
				f.add(name, "build", "removed", composeWhy["build"]+"; the service cannot be tested")
			default:
				f.add(name, "image", "removed", "the service has no valid image name; it cannot be tested")
			}
		}
	}
	if len(kept) == 0 {
		return nil, f, "refused"
	}
	out := Map{}
	for _, name := range sortedKeys(services) {
		if kept[name] {
			out[name] = sanitizeService(name, services[name].(Map), kept, networks, volumes, f)
		}
	}
	safe := Map{"services": out, "networks": networks}
	if len(volumes) > 0 {
		safe["volumes"] = volumes
	}
	f.add("", "networks", "note", "every network is isolated: the stack cannot reach the internet, the node or the node's network")
	if f.changed {
		return safe, f, "changed"
	}
	return safe, f, "safe"
}

// sanitizeService builds the safe settings of one service. kept names the services of the output; networks and
// volumes are the output's top-level maps (a named volume a service uses is declared there).
func sanitizeService(name string, spec Map, kept map[string]bool, networks, volumes Map, f *composeFindings) Map {
	s := Map{}
	drop := func(key, why string) {
		if why == "" {
			if why = composeWhy[key]; why == "" {
				why = composeWhyDefault
			}
		}
		f.add(name, composeKey(key), "removed", why)
	}
	badShape := "the value has a form the checker does not accept"
	for _, k := range sortedKeys(spec) {
		v := spec[k]
		switch k {
		case "image":
			s[k] = v
			if img, _ := v.(string); !strings.Contains(img, "@sha256:") {
				f.add(name, "image", "note", "the image is not pinned by digest (@sha256:...), so what runs can change between tests")
			}
		case "command", "entrypoint":
			if val, fits := composeStringOrList(v); fits {
				s[k] = val
			} else {
				drop(k, badShape)
			}
		case "environment":
			s[k] = composeEnvironment(name, v, f)
		case "working_dir":
			if p, isStr := composeString(v); isStr && composePathRe.MatchString(p) {
				s[k] = p
			} else {
				drop(k, badShape)
			}
		case "user":
			if u, isScalar := composeScalar(v); isScalar && composeUserRe.MatchString(u) {
				s[k] = u
			} else {
				drop(k, badShape)
			}
		case "hostname":
			if h, isStr := composeString(v); isStr && composeNameRe.MatchString(h) {
				s[k] = h
			} else {
				drop(k, badShape)
			}
		case "stop_signal":
			if sig, isStr := composeString(v); isStr && composeEnvRe.MatchString(sig) {
				s[k] = sig
			} else {
				drop(k, badShape)
			}
		case "stop_grace_period":
			if d, isStr := composeString(v); isStr && composeTimeRe.MatchString(d) {
				s[k] = d
			} else {
				drop(k, badShape)
			}
		case "read_only", "init", "tty", "stdin_open":
			if b, isBool := v.(bool); isBool {
				s[k] = b
			} else {
				drop(k, badShape)
			}
		case "platform":
			if p, isStr := composeString(v); isStr && composeImageRe.MatchString(p) {
				s[k] = p
			} else {
				drop(k, badShape)
			}
		case "profiles":
			if list := composeNames(v); list != nil {
				s[k] = list
			} else {
				drop(k, badShape)
			}
		case "depends_on":
			if d := composeDependsOn(v, kept); d != nil {
				s[k] = d
			}
		case "healthcheck":
			if h := composeHealthcheck(v); h != nil {
				s[k] = h
			} else {
				drop(k, badShape)
			}
		case "expose":
			list, _ := v.([]any)
			var ports []any
			for _, x := range list {
				if p, isScalar := composeScalar(x); isScalar && composePortRe.MatchString(p) && len(ports) < composeMaxList {
					ports = append(ports, p)
				}
			}
			if len(ports) > 0 {
				s[k] = ports
			}
		case "tmpfs":
			if list := composeTmpfs(v); list != nil {
				s[k] = list
			} else {
				drop(k, badShape)
			}
		case "volumes":
			if list := composeVolumes(name, v, volumes, f); len(list) > 0 {
				s[k] = list
			}
		case "networks":
			if list := composeNetworks(name, v, networks, f); len(list) > 0 {
				s[k] = list
			}
		case "network_mode":
			mode, _ := v.(string)
			switch {
			case mode == "none":
				s[k] = mode
			case strings.HasPrefix(mode, "service:") && kept[strings.TrimPrefix(mode, "service:")] && strings.TrimPrefix(mode, "service:") != name:
				s[k] = mode
			default:
				drop(k, "only none or service:NAME is allowed; host and container modes reach the node or its network")
			}
		case "restart":
			if v != "no" && v != false {
				f.add(name, k, "changed", "a test stack never restarts on its own; set to no")
			}
		case "mem_limit", "memswap_limit", "cpus", "pids_limit", "cap_drop":
			// read below: limits are clamped, cap_drop is always ALL
		case "security_opt":
			// The hardening this file writes itself is accepted silently, so that checking a sanitized document
			// again (the node's compose broker does) gives verdict "safe". Any other option is dropped; the
			// hardening is written below either way.
			if list, _ := v.([]any); len(list) != 1 || list[0] != "no-new-privileges:true" {
				drop(k, "")
			}
		default:
			if strings.HasPrefix(k, "x-") {
				continue // extension fields carry no meaning for compose
			}
			drop(k, "")
		}
	}
	// A service cannot use networks and network_mode together.
	if s["network_mode"] != nil {
		delete(s, "networks")
	}
	// Limits: the file's value when it is at most the cap, else the cap; the default when the file names none.
	mem := int64(composeMemDefault)
	if v, has := spec["mem_limit"]; has {
		if n, valid := composeMemBytes(v); valid && n >= 6<<20 && n <= composeMemMax {
			mem = n
		} else {
			mem = composeMemMax
			f.add(name, "mem_limit", "changed", "memory is capped at 2 GiB per service")
		}
	}
	s["mem_limit"], s["memswap_limit"] = mem, mem // equal values: no swap on the node
	cpus := composeCPUDefault
	if v, has := spec["cpus"]; has {
		n, valid := composeNumber(v)
		if str, isStr := v.(string); isStr {
			n, valid = 0, false
			if parsed, err := strconv.ParseFloat(str, 64); err == nil {
				n, valid = parsed, true
			}
		}
		if valid && n > 0 && n <= composeCPUMax {
			cpus = n
		} else {
			cpus = composeCPUMax
			f.add(name, "cpus", "changed", "CPU is capped at 2 per service")
		}
	}
	s["cpus"] = cpus
	pids := composePidsDefault
	if v, has := spec["pids_limit"]; has {
		if n, valid := composeNumber(v); valid && n >= 1 && n <= composePidsMax && n == math.Trunc(n) {
			pids = int(n)
		} else {
			pids = composePidsMax
			f.add(name, "pids_limit", "changed", "processes are capped at 512 per service")
		}
	}
	s["pids_limit"] = pids
	// SECURITY: hardening that is always written, whatever the file said (CIS Docker 5.3, 5.25).
	s["cap_drop"] = []any{"ALL"}
	s["security_opt"] = []any{"no-new-privileges:true"}
	s["restart"] = "no"
	// SECURITY: nothing of the node's environment is filled in (CWE-526).
	had := false
	escapeAll(s, &had)
	if had {
		f.add(name, "variables", "changed", "a ${VARIABLE} is not filled in on the test node; it is kept as plain text, give a literal value")
	}
	return s
}

// composeEnvironment keeps environment entries that carry their own value. An entry without a value ("- HOME", or
// "HOME:" with nothing) asks compose to copy the variable from the machine that runs it: dropped.
func composeEnvironment(service string, v any, f *composeFindings) Map {
	env := Map{}
	fromNode := false
	set := func(k string, val any) {
		if !composeEnvRe.MatchString(k) || len(env) >= composeMaxList {
			f.add(service, "environment", "removed", "a variable name is not a plain name, or there are too many")
			return
		}
		if val == nil {
			fromNode = true
			return
		}
		if s, isScalar := composeScalar(val); isScalar {
			env[k] = s
		} else {
			f.add(service, "environment", "removed", "a variable's value is not plain text")
		}
	}
	switch x := v.(type) {
	case Map:
		for _, k := range sortedKeys(x) {
			set(k, x[k])
		}
	case []any:
		for _, item := range x {
			s, _ := item.(string)
			if k, val, hasValue := strings.Cut(s, "="); hasValue {
				set(k, val)
			} else {
				set(k, nil)
			}
		}
	default:
		f.add(service, "environment", "removed", "the value has a form the checker does not accept")
	}
	if fromNode {
		f.add(service, "environment", "removed", "a variable without a value would be copied from the node's environment; give it a value")
	}
	return env
}

// composeNames returns a list of plain names, or nil when v is not one.
func composeNames(v any) []any {
	list, isList := v.([]any)
	if !isList || len(list) > composeMaxList {
		return nil
	}
	out := make([]any, 0, len(list))
	for _, x := range list {
		s, isStr := x.(string)
		if !isStr || !composeNameRe.MatchString(s) {
			return nil
		}
		out = append(out, s)
	}
	return out
}

// composeDependsOn keeps dependencies on services of the output (short list or long map form).
func composeDependsOn(v any, kept map[string]bool) any {
	switch x := v.(type) {
	case []any:
		var out []any
		for _, item := range x {
			if s, _ := item.(string); kept[s] {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	case Map:
		out := Map{}
		for _, dep := range sortedKeys(x) {
			if !kept[dep] {
				continue
			}
			entry := Map{"condition": "service_started"}
			spec, _ := x[dep].(Map)
			if c, _ := spec["condition"].(string); c == "service_healthy" || c == "service_completed_successfully" {
				entry["condition"] = c
			}
			if req, isBool := spec["required"].(bool); isBool {
				entry["required"] = req
			}
			out[dep] = entry
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// composeHealthcheck keeps the known fields of a health check. The test runs inside the service's own container.
func composeHealthcheck(v any) Map {
	spec, isMap := v.(Map)
	if !isMap {
		return nil
	}
	out := Map{}
	for _, k := range sortedKeys(spec) {
		val := spec[k]
		switch k {
		case "test":
			if t, fits := composeStringOrList(val); fits {
				out[k] = t
			}
		case "interval", "timeout", "start_period", "start_interval":
			if d, isStr := val.(string); isStr && composeTimeRe.MatchString(d) {
				out[k] = d
			}
		case "retries":
			if n, isNum := composeNumber(val); isNum && n >= 0 && n <= 100 && n == math.Trunc(n) {
				out[k] = int(n)
			}
		case "disable":
			if b, isBool := val.(bool); isBool {
				out[k] = b
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// composeTmpfs keeps in-memory mounts given as container paths (options are dropped).
func composeTmpfs(v any) []any {
	list, isList := v.([]any)
	if s, isStr := v.(string); isStr {
		list, isList = []any{s}, true
	}
	if !isList || len(list) > composeMaxList {
		return nil
	}
	out := make([]any, 0, len(list))
	for _, x := range list {
		s, _ := x.(string)
		p, _, _ := strings.Cut(s, ":")
		if !composePathRe.MatchString(p) || strings.Contains(p, "..") {
			return nil
		}
		out = append(out, p)
	}
	return out
}

// composeVolumes keeps the mounts of a service that cannot name a path of the node: a named volume
// ("data:/var/lib/x[:ro]"), an anonymous volume ("/var/lib/x") and the long forms of type volume and tmpfs.
// Everything else is a bind mount in some spelling and is dropped.
//
// SECURITY: this is the control against reading or writing the volunteer's files and against taking the Docker
// socket (CWE-22, CWE-552, CIS Docker 5.5, 5.31). The source of a kept mount must match composeVolRe, which has no
// "/", "\", "~", "." first character, ":" or "$" and is at least two characters long, so no path, drive letter or
// variable fits.
func composeVolumes(service string, v any, volumes Map, f *composeFindings) []any {
	list, isList := v.([]any)
	if !isList {
		f.add(service, "volumes", "removed", "the value has a form the checker does not accept")
		return nil
	}
	var out []any
	bind := func() {
		f.add(service, "volumes", "removed", "a mount of a path of the node (a bind mount) is never allowed; put the files in the image or use a named volume")
	}
	okTarget := func(p string) bool { return composePathRe.MatchString(p) && !strings.Contains(p, "..") }
	for _, item := range list {
		if len(out) >= composeMaxList {
			f.add(service, "volumes", "removed", "too many mounts")
			break
		}
		// Kept mounts are always written in the long form, so compose never parses a short string again.
		switch x := item.(type) {
		case string:
			parts := strings.Split(x, ":")
			switch {
			case len(parts) == 1 && okTarget(parts[0]):
				out = append(out, Map{"type": "volume", "target": parts[0]}) // anonymous volume
			case (len(parts) == 2 || len(parts) == 3) && composeVolRe.MatchString(parts[0]) && okTarget(parts[1]):
				entry := Map{"type": "volume", "source": parts[0], "target": parts[1]}
				if len(parts) == 3 && parts[2] == "ro" {
					entry["read_only"] = true
				}
				volumes[parts[0]] = Map{}
				out = append(out, entry)
			default:
				bind()
			}
		case Map:
			typ, _ := x["type"].(string)
			target, _ := x["target"].(string)
			source, hasSource := x["source"].(string)
			switch {
			case typ == "tmpfs" && okTarget(target):
				out = append(out, Map{"type": "tmpfs", "target": target})
			case typ == "volume" && okTarget(target) && x["source"] == nil:
				out = append(out, Map{"type": "volume", "target": target})
			case typ == "volume" && okTarget(target) && hasSource && composeVolRe.MatchString(source):
				entry := Map{"type": "volume", "source": source, "target": target}
				volumes[source] = Map{}
				if ro, _ := x["read_only"].(bool); ro {
					entry["read_only"] = true
				}
				out = append(out, entry)
			default:
				bind()
			}
		default:
			bind()
		}
	}
	return out
}

// composeNetworks keeps the networks of a service that the file declares (all of them isolated in the output).
func composeNetworks(service string, v any, networks Map, f *composeFindings) []any {
	var names []string
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if s, isStr := item.(string); isStr {
				names = append(names, s)
			}
		}
	case Map:
		names = sortedKeys(x)
		for _, n := range names {
			if spec, _ := x[n].(Map); len(spec) > 0 {
				f.add(service, "networks", "removed", "per-network settings (addresses, aliases) are not used on a test network")
				break
			}
		}
	}
	var out []any
	for _, n := range names {
		if _, declared := networks[n]; declared {
			out = append(out, n)
		} else {
			f.add(service, "networks", "removed", "the service names a network the file does not declare")
		}
	}
	return out
}
