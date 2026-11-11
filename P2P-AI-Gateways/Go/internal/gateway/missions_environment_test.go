package gateway

import (
	"strings"
	"testing"
)

// TestEnvironmentNote: the run is told where it is tested, what is not tested, and never gets a note without data.
func TestEnvironmentNote(t *testing.T) {
	if environmentNote("", []string{"x"}) != "" {
		t.Fatal("unknown environment: no note")
	}
	one := environmentNote("linux debian 12 amd64 (image p2p-ai/sandbox:dev)", nil)
	if !strings.Contains(one, "tested on linux debian 12 amd64") || !strings.Contains(one, "No other operating-system environment is available") {
		t.Fatalf("single environment note: %q", one)
	}
	two := environmentNote("linux debian 12 amd64", []string{"linux ubuntu 26.04 amd64", "windows 11 amd64"})
	if !strings.Contains(two, "does not test on them: linux ubuntu 26.04 amd64; windows 11 amd64.") || !strings.Contains(two, "do not claim") {
		t.Fatalf("multi environment note: %q", two)
	}
}

// TestEnvText: a capability record becomes one cleaned, bounded line.
func TestEnvText(t *testing.T) {
	if envText(nil) != "" {
		t.Fatal("nil record")
	}
	p := &PlatformCaps{OS: PlatformOS{Family: "linux", Distro: "debian", Version: "12", Arch: "amd64"}, Image: &PlatformImage{Name: "p2p-ai/sandbox", Tag: "dev"}}
	if got := envText(p); got != "linux debian 12 amd64 (image p2p-ai/sandbox:dev)" {
		t.Fatalf("envText = %q", got)
	}
	p.Image = &PlatformImage{Name: strings.Repeat("x", 500)}
	if len(envText(p)) > maxMissionEnvText+3 {
		t.Fatalf("not bounded: %d", len(envText(p)))
	}
}

// TestMissionEnvironment: the project's node is "here", other nodes' distinct environments are listed, and nodes below
// the needed trust are not described.
func TestMissionEnvironment(t *testing.T) {
	g := &Gateway{}
	if here, others := g.missionEnvironment("p1", TrustPublic); here != "" || others != nil {
		t.Fatal("no attach: nothing known")
	}
	deb := &PlatformCaps{OS: PlatformOS{Family: "linux", Distro: "debian", Version: "12", Arch: "amd64"}}
	ubu := &PlatformCaps{OS: PlatformOS{Family: "linux", Distro: "ubuntu", Version: "26.04", Arch: "amd64"}}
	win := &PlatformCaps{OS: PlatformOS{Family: "windows", Version: "11", Arch: "amd64"}}
	pub := func() *Node { return &Node{} }
	a := &nodeAttach{g: g, peers: map[string]*attachedPeer{
		"a": {peerID: "a", platform: ubu, sandbox: &sandboxCaps{Platform: deb}, node: pub()}, // checks run in the sandbox: debian
		"b": {peerID: "b", platform: ubu, node: pub()},
		"c": {peerID: "c", platform: win, node: pub()},
		"d": {peerID: "d", platform: deb, node: pub()}, // same as here: not listed
		"e": {peerID: "e", platform: win},              // no node record: not described
	}}
	a.wsync.projects = map[string]*projectSync{"p1": {PeerID: "a", State: "ready"}, "p2": {PeerID: "a", State: "pending"}}
	g.attach = a
	here, others := g.missionEnvironment("p1", TrustPublic)
	if here != "linux debian 12 amd64" || len(others) != 2 || others[0] != "linux ubuntu 26.04 amd64" || others[1] != "windows 11 amd64" {
		t.Fatalf("here=%q others=%v", here, others)
	}
	if here, _ := g.missionEnvironment("p2", TrustPublic); here != "" {
		t.Fatalf("a copy that is not ready has no environment yet: %q", here)
	}
}
