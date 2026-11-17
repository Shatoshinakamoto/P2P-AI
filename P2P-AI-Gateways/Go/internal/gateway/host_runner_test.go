package gateway

// host_runner_test.go -- the gateway rules for host runners (ADR-028,
// docs/features/tandemforge-interop.md section 2.2): the sandbox record's "isolation" field and
// the three switches GATEWAY_ACCEPT_HOST_RUNNERS, GATEWAY_ACCEPT_POLICY_ONLY_RUNNERS and
// GATEWAY_PUBLIC_HOST_CODE, all off by default.
//
// Security properties checked: an unknown isolation is refused (fail closed, CWE-20); a policy-only
// runner must say network "host"; a host runner gets no code unless the operator accepts its kind
// (NIST AC-4, CM-7); public-network code never reaches a host runner without its own switch; the
// narrower switches cannot be set alone (CWE-636).

import (
	"strings"
	"testing"
)

func hostRecord(isolation, network string) Map {
	m := sandboxRecord(network)
	m["isolation"] = isolation
	return m
}

func TestParseSandboxCapsIsolation(t *testing.T) {
	for _, c := range []struct {
		rec  Map
		want string // "" = refused
	}{
		{sandboxRecord("none"), isoContainer}, // a record without the field means container
		{hostRecord("container", "none"), isoContainer},
		{hostRecord("host-os", "none"), isoHostOS},
		{hostRecord("policy-only", "host"), isoPolicyOnly},
		{hostRecord("host-os", "host"), ""},     // host-os must block the network
		{hostRecord("policy-only", "none"), ""}, // policy-only cannot claim to block it
		{hostRecord("container", "host"), ""},   // nor can a container say host
		{hostRecord("vm", "none"), ""},          // unknown value: fail closed
		{hostRecord("Host-OS", "none"), ""},     // exact words only
		{hostRecord("", "none"), ""},            // an empty string is not "absent"
		{func() Map { m := sandboxRecord("none"); m["isolation"] = 1.0; return m }(), ""},
	} {
		s, err := parseSandboxCaps(c.rec)
		switch {
		case c.want == "" && err == nil:
			t.Errorf("%v / %v: accepted", c.rec["isolation"], c.rec["network"])
		case c.want != "" && (err != nil || s.Isolation != c.want):
			t.Errorf("%v / %v: %v %+v, want %s", c.rec["isolation"], c.rec["network"], err, s, c.want)
		}
	}
}

func TestRunnerAcceptedAndPublicCode(t *testing.T) {
	type sw struct{ host, policy, public bool }
	for _, c := range []struct {
		sw                          sw
		container, hostOS, policyOK bool
	}{
		{sw{}, true, false, false},
		{sw{host: true}, true, true, false},
		{sw{host: true, policy: true}, true, true, true},
		{sw{policy: true}, true, false, false}, // refused by Validate anyway; still closed here
	} {
		cfg := DefaultConfig()
		cfg.AcceptHostRunners, cfg.AcceptPolicyOnlyRunners, cfg.PublicHostCode = c.sw.host, c.sw.policy, c.sw.public
		got := [3]bool{runnerAccepted(&cfg, &sandboxCaps{Isolation: isoContainer}),
			runnerAccepted(&cfg, &sandboxCaps{Isolation: isoHostOS}), runnerAccepted(&cfg, &sandboxCaps{Isolation: isoPolicyOnly})}
		if got != [3]bool{c.container, c.hostOS, c.policyOK} {
			t.Errorf("switches %+v: accepted = %v", c.sw, got)
		}
		if runnerAccepted(&cfg, &sandboxCaps{Isolation: "vm"}) {
			t.Error("unknown isolation accepted")
		}
	}
	cfg := DefaultConfig()
	host := &attachedPeer{sandbox: &sandboxCaps{Isolation: isoHostOS}}
	box := &attachedPeer{sandbox: &sandboxCaps{Isolation: isoContainer}}
	if hostCodeAllowed(&cfg, host, originPublicNetwork) || !hostCodeAllowed(&cfg, host, "public") ||
		!hostCodeAllowed(&cfg, host, "admin") || !hostCodeAllowed(&cfg, box, originPublicNetwork) {
		t.Fatal("public-network code rule without GATEWAY_PUBLIC_HOST_CODE")
	}
	cfg.PublicHostCode = true
	if !hostCodeAllowed(&cfg, host, originPublicNetwork) {
		t.Fatal("GATEWAY_PUBLIC_HOST_CODE did not allow public-network code")
	}
}

func TestHostRunnerConfig(t *testing.T) {
	base := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_ENROLL_TOKEN": enroll}
	load := func(extra map[string]string) (Config, error) {
		return ConfigFromEnv(func(k string) string {
			if v, ok := extra[k]; ok {
				return v
			}
			return base[k]
		})
	}
	c, err := load(nil)
	if err != nil || c.AcceptHostRunners || c.AcceptPolicyOnlyRunners || c.PublicHostCode {
		t.Fatalf("defaults must be off: %v %+v", err, c)
	}
	c, err = load(map[string]string{"GATEWAY_ACCEPT_HOST_RUNNERS": "true", "GATEWAY_ACCEPT_POLICY_ONLY_RUNNERS": "on",
		"GATEWAY_PUBLIC_HOST_CODE": "1"})
	if err != nil || !c.AcceptHostRunners || !c.AcceptPolicyOnlyRunners || !c.PublicHostCode {
		t.Fatalf("all on: %v", err)
	}
	if c, err = load(map[string]string{"GATEWAY_ACCEPT_HOST_RUNNERS": "maybe"}); err != nil || c.AcceptHostRunners {
		t.Fatalf("an odd word must mean off: %v", err)
	}
	for _, k := range []string{"GATEWAY_ACCEPT_POLICY_ONLY_RUNNERS", "GATEWAY_PUBLIC_HOST_CODE"} {
		if _, err := load(map[string]string{k: "true"}); err == nil || !strings.Contains(err.Error(), "GATEWAY_ACCEPT_HOST_RUNNERS") {
			t.Errorf("%s alone: %v", k, err)
		}
	}
}

// TestRunsHostRunnerGate runs POST /v1/runs against a fake node that reports each isolation.
func TestRunsHostRunnerGate(t *testing.T) {
	for _, c := range []struct {
		name     string
		host, po bool
		rec      Map
		want     int
	}{
		{"container, defaults", false, false, sandboxRecord("none"), 200},
		{"host-os, defaults", false, false, hostRecord("host-os", "none"), 503},
		{"host-os, accepted", true, false, hostRecord("host-os", "none"), 200},
		{"policy-only, host only", true, false, hostRecord("policy-only", "host"), 503},
		{"policy-only, both", true, true, hostRecord("policy-only", "host"), 200},
		{"unknown isolation, both", true, true, hostRecord("vm", "none"), 503},
	} {
		t.Run(c.name, func(t *testing.T) {
			ae := setupAttach(t, func(cfg *Config) {
				cfg.Exec, cfg.AttachmentDir, cfg.RunProbe = "all", t.TempDir(), "off"
				cfg.AcceptHostRunners, cfg.AcceptPolicyOnlyRunners = c.host, c.po
			})
			f := newFakeNode(t, ae)
			f.attach(enroll)
			f.run()
			defer f.shutdown()
			f.sendCapsWith(Map{"sandbox": c.rec, "mode": "PUBLIC"})
			zip := zipOf(t, map[string]string{"out/a.txt": "x"})
			f.setRunJob(func(b Map) Map { return evidenceFor(b, zip, "") })
			r := ae.call("POST", "/v1/runs", ae.userKey(-1), sandboxRunBody(nil))
			eq(t, r.status, c.want, r.text)
			if c.want != 200 && len(f.runJobs()) != 0 {
				t.Fatal("a run_job reached a runner this gateway does not accept")
			}
		})
	}
}
