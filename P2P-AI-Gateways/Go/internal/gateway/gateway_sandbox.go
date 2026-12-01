// gateway_sandbox.go runs the gateway's own sandbox inside the gateway process (GATEWAY_SANDBOX=local, ADR-037 P3b,
// EXPERIMENTAL; docs/features/desktop-config-gateway-sandbox.md section 2.4).
//
// How it works: the maintainer chose a built-in tools node (2026-12-01, "Built-in tools node"). With
// GATEWAY_SANDBOX=local the gateway starts the Go node's code (package builtin of P2P-AI-Nodes/Go) in a goroutine
// with role "tools". That node attaches to this gateway's own node listener like any other node (signed hello,
// enrollment token, TLS), keeps project copies in GATEWAY_SANDBOX_DATA_DIR and forwards gateway-signed jobs to a
// p2psandbox runner over GATEWAY_SANDBOX_SOCKET. So every tool feature (copies, runs, workspace tools, sessions)
// keeps one code path, and the runner keeps its own container, UID and no network.
//
//	New                -> prepareBuiltinSandbox: make or read the node key, add its peer id to LocalToolPeers
//	ListenAndServe     -> startBuiltinSandbox: start the node after the node listener is open
//	Close              -> stopBuiltinSandbox: the node drains its jobs and stops
//
// Inputs / trust boundaries: all settings are operator configuration, allow-listed in validSandboxConfig. The node
// verifies every command's signature with this gateway's public key (in memory, CWE-345); the runner checks it
// again. The node is listed in LocalToolPeers by the peer id of its own Ed25519 key, so it gets trust "private" and
// needs no approval (tool_host.go), like the volunteer overlay's separate tools node.
//
// SECURITY controls:
//   - Off by default (NIST CM-7); "local" needs the node listener and an enrollment token (it enrolls like any node).
//   - Strict settings: absolute paths, a socket path of at most 99 bytes, https:// to the listener, or http:// only to
//     a loopback address (CWE-20, CWE-319); TLS verification is never turned off (CWE-295).
//   - The enrollment token and the gateway's public key are passed in memory; nothing secret is written. The node's
//     private key is created owner-only in its data folder (NIST SC-12, CWE-732).
//   - The node has role "tools": it never asks Ollama and reports no models (NODE-SPEC section 10).
//
// Dependencies: github.com/shatoshinakamoto/p2p-ai-nodes/go/builtin (this repository's Go node, replace directive in
// go.mod; no third-party code beyond what the node already uses).
package gateway

import (
	"errors"
	"net"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/builtin"
)

// GATEWAY_SANDBOX values.
const (
	sandboxOff   = "off"
	sandboxLocal = "local"
)

// builtinSandbox holds the built-in tools node.
type builtinSandbox struct {
	mu     sync.Mutex
	peerID string
	node   *builtin.Node
}

// validSandboxConfig checks the GATEWAY_SANDBOX settings (called from Config.Validate).
//
// Security: allow-lists every value; "local" refuses to start without everything it needs rather than run a node
// that can never attach (fail closed, CWE-636).
func validSandboxConfig(c *Config) error {
	switch c.Sandbox {
	case "", sandboxOff:
		if c.SandboxSocket != "" || c.SandboxDataDir != "" || c.SandboxNodeURL != "" || c.SandboxNodeCAFile != "" {
			return errors.New("GATEWAY_SANDBOX_* settings need GATEWAY_SANDBOX=local")
		}
		return nil
	case sandboxLocal:
	default:
		return errors.New("GATEWAY_SANDBOX must be off or local")
	}
	if c.NodeListen == "" || c.EnrollToken == "" {
		return errors.New("GATEWAY_SANDBOX=local needs GATEWAY_NODE_LISTEN and GATEWAY_ENROLL_TOKEN (its node enrolls like any node)")
	}
	// SECURITY: a Unix socket path is at most 108 bytes on Linux; the node allows 99 (CWE-20). It is checked as a
	// slash path whatever the host OS, the same rule as the node's sandbox_socket (it starts with "/"), so a setting
	// the gateway accepts is one its built-in node accepts too (Windows nodes use sandbox_addr instead).
	if !strings.HasPrefix(c.SandboxSocket, "/") || len(c.SandboxSocket) > 99 || path.Clean(c.SandboxSocket) != c.SandboxSocket {
		return errors.New("GATEWAY_SANDBOX_SOCKET must be a clean absolute path of at most 99 bytes")
	}
	if !filepath.IsAbs(c.SandboxDataDir) || filepath.Clean(c.SandboxDataDir) != c.SandboxDataDir || c.SandboxDataDir == "/" {
		return errors.New("GATEWAY_SANDBOX_DATA_DIR must be a clean absolute folder path")
	}
	if c.SandboxNodeCAFile != "" && !filepath.IsAbs(c.SandboxNodeCAFile) {
		return errors.New("GATEWAY_SANDBOX_NODE_CA_FILE must be an absolute path")
	}
	u, err := url.Parse(c.SandboxNodeURL)
	if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("GATEWAY_SANDBOX_NODE_URL must be http(s)://host:port of this gateway's node listener")
	}
	switch u.Scheme {
	case "https":
	case "http":
		// SECURITY: plain HTTP only inside this computer (CWE-319).
		ip := net.ParseIP(u.Hostname())
		if !(u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())) {
			return errors.New("GATEWAY_SANDBOX_NODE_URL must be https:// unless it is a loopback address")
		}
		if c.SandboxNodeCAFile != "" {
			return errors.New("GATEWAY_SANDBOX_NODE_CA_FILE needs an https:// GATEWAY_SANDBOX_NODE_URL")
		}
	default:
		return errors.New("GATEWAY_SANDBOX_NODE_URL must be http(s)://")
	}
	return nil
}

// builtinNodeName is the built-in node's name: the gateway id plus "-sandbox", cut to the node's 64 characters.
func builtinNodeName(gatewayID string) string {
	name := gatewayID + "-sandbox"
	if len(name) > 64 {
		name = gatewayID[:64-len("-sandbox")] + "-sandbox"
	}
	return name
}

// prepareBuiltinSandbox makes (or reads) the built-in node's key and lists its peer id as a local tools node.
// It does nothing unless GATEWAY_SANDBOX=local and node attachment is on.
func (g *Gateway) prepareBuiltinSandbox() error {
	if g.Cfg.Sandbox != sandboxLocal || g.attach == nil {
		return nil
	}
	if err := validSandboxConfig(&g.Cfg); err != nil {
		return err
	}
	id, err := builtin.PeerID(g.Cfg.SandboxDataDir)
	if err != nil {
		return err
	}
	if !peerIDRe.MatchString(id) {
		return errors.New("the built-in node's peer id is malformed")
	}
	g.sandbox = &builtinSandbox{peerID: id}
	for _, p := range g.Cfg.LocalToolPeers {
		if p == id {
			return nil
		}
	}
	// A copy, so a Config value shared with the caller is not changed under it.
	g.Cfg.LocalToolPeers = append(append([]string(nil), g.Cfg.LocalToolPeers...), id)
	return nil
}

// startBuiltinSandbox starts the built-in tools node (after the node listener is open).
func (g *Gateway) startBuiltinSandbox() error {
	if g.sandbox == nil || g.attach == nil {
		return nil
	}
	g.sandbox.mu.Lock()
	defer g.sandbox.mu.Unlock()
	if g.sandbox.node != nil {
		return nil
	}
	n, err := builtin.Start(builtin.Options{
		Name: builtinNodeName(g.Cfg.GatewayID), GatewayURL: strings.TrimRight(g.Cfg.SandboxNodeURL, "/"),
		CAFile: g.Cfg.SandboxNodeCAFile, GatewayID: g.Cfg.GatewayID, GatewayPublicKeyHex: g.attach.ident.PublicHex(),
		EnrollToken: g.Cfg.EnrollToken, DataDir: g.Cfg.SandboxDataDir, SandboxSocket: g.Cfg.SandboxSocket,
	})
	if err != nil {
		return err
	}
	if n.PeerIDOf() != g.sandbox.peerID {
		// The key changed between New and now (someone replaced the file): refuse rather than route to a stranger.
		n.Stop()
		return errors.New("the built-in node's key changed since start-up")
	}
	g.sandbox.node = n
	g.log.Info("built-in sandbox node started", "peer_id", g.sandbox.peerID, "socket", g.Cfg.SandboxSocket)
	return nil
}

// stopBuiltinSandbox stops the built-in tools node, if any. Safe to call more than once.
func (g *Gateway) stopBuiltinSandbox() {
	if g.sandbox == nil {
		return
	}
	g.sandbox.mu.Lock()
	n := g.sandbox.node
	g.sandbox.node = nil
	g.sandbox.mu.Unlock()
	n.Stop()
}
