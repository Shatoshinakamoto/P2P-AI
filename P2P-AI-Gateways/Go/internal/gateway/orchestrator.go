// orchestrator.go - ADR-039 M3a: the Dev-Orchestrator mode of the Go gateway (GATEWAY_ROLE=dev-orchestrator).
//
// Purpose: a Dev-Orchestrator is one developer's own hub (plan docs/features/multi-upstream-dev-orchestrators-plan.md
// Part B and C). It gathers nodes that opted in ("help Dev-Orchestrators") into capped slot pools and serves only its
// owner. This file holds the mode's settings and rules:
//   - the role switch and its lock-down: in this mode the settings that would open the gateway to other people
//     (federation member or hub, the master gateway, open node enrollment, open discovery enrollment, client access
//     in the advert, an offered federation hub) are refused at start;
//   - the slot caps (GATEWAY_ORCH_SLOTS_*), which can only be lowered below Pheonix's defaults (section 4.2);
//   - the open_slots record the signed discovery advert carries in this mode (discovery_advertise.go), in the exact
//     shape every strict advert parser checks (advert_role.go, ADR-039 M0).
//
// Later M3 steps add slot enrollment with measured classes, leases and the standby list; until then open_slots equals
// the caps and nodes still need the normal enrollment token or operator approval.
//
// Inputs: GATEWAY_ROLE and GATEWAY_ORCH_SLOTS_* (config.go parseEnv), the rest of Config for the lock-down check.
// Outputs: validation errors (config.go validateRules) and the open_slots map for the advert.
//
// Security: deny by default (NIST AC-3, AC-6): the role is a closed set, the caps are integers in [0, default] and
// anything else is a start-up error (CWE-20); a Dev-Orchestrator never federates, never joins the master gateway and
// never lets nodes in without a token or approval, so the mode cannot be used to run a public gateway past its caps
// (CWE-284). The advert lists counts only, never node names or addresses (CWE-200).
//
// Dependencies: standard library only.
package gateway

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The two values of GATEWAY_ROLE.
const (
	roleGateway         = "gateway"
	roleDevOrchestrator = "dev-orchestrator"
	// orchSwarmMembers and orchSwarmHead are the GATEWAY_ORCH_SWARM_COUNT values (ADR-039 M6, owner's answer
	// 2026-12-07: members by default, head-only supported as an option).
	orchSwarmMembers = "members"
	orchSwarmHead    = "head"
)

// orchModelPools are the six model slot pools, in a fixed order, with Pheonix's default caps (ADR-039 section 4.2).
// The keys are the advert's open_slots keys; the GATEWAY_ORCH_SLOTS_ setting is the key in upper case.
var orchModelPools = []struct {
	Key string
	Max int
}{
	{"big_nexus", 10}, {"big_ollama", 5}, {"medium_nexus", 20}, {"medium_ollama", 10}, {"small_nexus", 40},
	{"small_ollama", 20},
}

// orchToolsMax and orchToolsPerOSMax are the tools pool defaults: 12 places in total, 3 for each sandbox OS (O4).
const (
	orchToolsMax      = 12
	orchToolsPerOSMax = 3
)

// orchSandboxOS is the fixed order of the tools places by OS (the advert's tools_<os> keys).
var orchSandboxOS = []string{"linux", "windows", "mac", "universal"}

// OrchSlots are the Dev-Orchestrator's slot caps after GATEWAY_ORCH_SLOTS_*: each model pool, the tools total and the
// tools places per OS. Zero values mean "pool closed".
type OrchSlots struct {
	Pools      map[string]int
	Tools      int
	ToolsPerOS int
}

// defaultOrchSlots returns the caps with nothing lowered.
func defaultOrchSlots() OrchSlots {
	s := OrchSlots{Pools: map[string]int{}, Tools: orchToolsMax, ToolsPerOS: orchToolsPerOSMax}
	for _, p := range orchModelPools {
		s.Pools[p.Key] = p.Max
	}
	return s
}

// slotCap reads one GATEWAY_ORCH_SLOTS_* value: a whole number from 0 to max, default max.
//
// raw is the setting as text ("" = not set). Returns the cap or an error naming the setting.
// SECURITY: caps only lower the defaults; a larger, negative or non-integer value fails the start instead of being
// clamped, so a typo never opens more slots than the operator meant (CWE-20, NIST CM-6).
func slotCap(name, raw string, max int) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return max, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 || v > max {
		return 0, fmt.Errorf("GATEWAY_%s must be a whole number from 0 to %d (caps can only be lowered)", name, max)
	}
	return v, nil
}

// orchSlotKeys maps each GATEWAY_ORCH_SLOTS_ setting (without GATEWAY_) to its pool key and default cap.
var orchSlotKeys = []struct {
	Setting, Pool string
	Max           int
}{
	{"ORCH_SLOTS_BIG_NEXUS", "big_nexus", 10}, {"ORCH_SLOTS_BIG_OLLAMA", "big_ollama", 5},
	{"ORCH_SLOTS_MEDIUM_NEXUS", "medium_nexus", 20}, {"ORCH_SLOTS_MEDIUM_OLLAMA", "medium_ollama", 10},
	{"ORCH_SLOTS_SMALL_NEXUS", "small_nexus", 40}, {"ORCH_SLOTS_SMALL_OLLAMA", "small_ollama", 20},
	{"ORCH_SLOTS_TOOLS", "tools", orchToolsMax}, {"ORCH_SLOTS_TOOLS_PER_OS", "tools_per_os", orchToolsPerOSMax},
}

// parseOrchSlots turns the raw GATEWAY_ORCH_SLOTS_* values (setting name without GATEWAY_ -> text, "" = not set;
// read in config.go parseEnv) into caps. Returns the caps or the first error. The tools per-OS cap may not exceed the
// tools total.
func parseOrchSlots(raw map[string]string) (OrchSlots, error) {
	s := defaultOrchSlots()
	for _, k := range orchSlotKeys {
		v, err := slotCap(k.Setting, raw[k.Setting], k.Max)
		if err != nil {
			return s, err
		}
		switch k.Pool {
		case "tools":
			s.Tools = v
		case "tools_per_os":
			s.ToolsPerOS = v
		default:
			s.Pools[k.Pool] = v
		}
	}
	if s.ToolsPerOS > s.Tools {
		return s, errors.New("GATEWAY_ORCH_SLOTS_TOOLS_PER_OS must not exceed GATEWAY_ORCH_SLOTS_TOOLS")
	}
	return s, nil
}

// validateOrchestrator checks GATEWAY_ROLE and, in dev-orchestrator mode, the lock-down rules.
//
// Returns nil for a plain gateway (the slot settings are ignored there) and for a dev-orchestrator whose settings keep
// it private. SECURITY: each rule closes one way other people could use this hub (NIST AC-3, AC-6, CWE-284); the
// errors name settings only, never values (CWE-209).
func (c *Config) validateOrchestrator() error {
	// ADR-039 M6: the swarm count mode is an allow-listed value; "head" only means something on a Dev-Orchestrator
	// (CWE-20, NIST CM-6).
	switch c.OrchSwarmCount {
	case orchSwarmMembers, "":
	case orchSwarmHead:
		if c.Role != roleDevOrchestrator {
			return errors.New("GATEWAY_ORCH_SWARM_COUNT=head needs GATEWAY_ROLE=dev-orchestrator")
		}
	default:
		return errors.New("GATEWAY_ORCH_SWARM_COUNT must be members or head")
	}
	switch c.Role {
	case roleGateway:
		return nil
	case roleDevOrchestrator:
	default:
		return errors.New("GATEWAY_ROLE must be gateway or dev-orchestrator")
	}
	switch {
	case c.Federation == "on":
		return errors.New("GATEWAY_ROLE=dev-orchestrator: GATEWAY_FEDERATION must stay off (a Dev-Orchestrator serves only its owner)")
	case c.FederationHub == "on":
		return errors.New("GATEWAY_ROLE=dev-orchestrator: GATEWAY_FEDERATION_HUB must stay off")
	case c.Master == "on":
		return errors.New("GATEWAY_ROLE=dev-orchestrator: GATEWAY_MASTER must stay off")
	case c.DiscoveryHubURL != "":
		return errors.New("GATEWAY_ROLE=dev-orchestrator: GATEWAY_DISCOVERY_HUB_URL must be empty (no federation hub is offered)")
	case clientAccessOn(c):
		return errors.New("GATEWAY_ROLE=dev-orchestrator: GATEWAY_DISCOVERY_CLIENT_ACCESS must stay off (no public client access)")
	case c.NodeOpenEnrollment:
		return errors.New("GATEWAY_ROLE=dev-orchestrator: GATEWAY_NODE_OPEN_ENROLLMENT must stay off (nodes join through slots)")
	case c.DiscoveryEnrollment == "open":
		return errors.New("GATEWAY_ROLE=dev-orchestrator: GATEWAY_DISCOVERY_ENROLLMENT must not be open")
	}
	return nil
}

// openSlots returns the advert's open_slots record for the caps s: free places per pool, with the swarm entry places
// (up to half of each Nexus pool, choice O9) and the tools places per OS (choice O4).
//
// filled maps a pool key to the places already taken (nil = none). Every value is clamped to [0, cap], so the record
// always passes advertRoleOK. SECURITY: counts only (CWE-200).
func openSlots(s OrchSlots, filled map[string]int) map[string]any {
	free := func(key string, cap int) int64 {
		return int64(min(cap, max(0, cap-filled[key])))
	}
	out := map[string]any{}
	for _, p := range orchModelPools {
		out[p.Key] = free(p.Key, s.Pools[p.Key])
	}
	for _, size := range []string{"big", "medium", "small"} {
		pool := out[size+"_nexus"].(int64)
		half := free("swarm_"+size, s.Pools[size+"_nexus"]/2)
		out["swarm_"+size] = min(half, pool)
	}
	toolsLeft := max(0, s.Tools-filled["tools"])
	for _, os := range orchSandboxOS {
		out["tools_"+os] = min(free("tools_"+os, s.ToolsPerOS), int64(toolsLeft))
	}
	return out
}
