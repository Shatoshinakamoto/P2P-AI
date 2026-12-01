// Package builtin runs the Go node inside another program as a tools-only node (ADR-037 P3b, EXPERIMENTAL).
//
// Purpose: the gateway's own sandbox without a second node container. The Go gateway imports this package and, with
// GATEWAY_SANDBOX=local, starts one node in its own process with role "tools": it attaches to that gateway's node
// listener like any node (signed hello, enrollment token, TLS), holds project copies in a data folder and forwards
// gateway-signed jobs to a p2psandbox runner over its Unix socket. Every tool feature (copies, runs, workspace tools,
// sessions) therefore keeps the one code path the node already has. The node package is internal to this module,
// so this small public package is the only way in.
//
// Inputs and trust boundaries: Options come from the embedding program's own validated configuration (trusted). The
// node still verifies every command's Ed25519 signature with the gateway's public key (CWE-345) and talks to the
// runner only through the socket; the runner checks the signature again and has no network.
// Security: role "tools" is forced (the node never asks Ollama and reports no models); no status listener is opened;
// master and public-network work stay off; the enrollment token is passed in memory, never written (CWE-798); the
// identity key is created owner-only (0600) in the data folder (NIST SC-12, CWE-732). Options are checked by the
// node's own config validation (ParseConfig), so this package cannot build a config the node would refuse.
// Dependencies: the node package of this module only (standard library otherwise).
package builtin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
)

// Options configures the built-in tools node. Every field is required unless marked optional.
type Options struct {
	// Name is the node name (1-64 of A-Z a-z 0-9 . _ -).
	Name string
	// GatewayURL is the embedding gateway's node listener, https:// (or http:// on loopback for tests).
	GatewayURL string
	// CAFile (optional) is a CA bundle that signed the gateway's certificate; empty uses the system roots.
	CAFile string
	// GatewayID and GatewayPublicKeyHex are the gateway's id and its 64-hex node signing key.
	GatewayID, GatewayPublicKeyHex string
	// EnrollToken is the gateway's enrollment token (16-512 visible ASCII), kept in memory.
	EnrollToken string
	// DataDir holds the identity key (node-go.key) and the project copies (copies/). An absolute path.
	DataDir string
	// SandboxSocket is the p2psandbox runner's Unix socket (absolute, at most 99 bytes).
	SandboxSocket string
	// HeartbeatS (optional, default 5) is the poll interval in seconds.
	HeartbeatS float64
}

// Node is a running built-in node.
type Node struct {
	n    *node.Node
	done chan int
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// KeyFile is the identity key's path inside a data folder.
func KeyFile(dataDir string) string { return filepath.Join(dataDir, "node-go.key") }

// PeerID creates the identity key in dataDir if it is missing (owner-only) and returns the node's peer id (40 hex),
// so the gateway can list its own node in GATEWAY_LOCAL_TOOL_PEERS before the node attaches.
//
// Security: an existing key is read, never replaced; only the public id is returned (NIST SC-12).
func PeerID(dataDir string) (string, error) {
	if !filepath.IsAbs(dataDir) {
		return "", errors.New("builtin: data folder must be an absolute path")
	}
	// SECURITY: the folder holds a private key and project copies: owner only (CWE-732).
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", errors.New("builtin: cannot create the data folder")
	}
	id, err := node.LoadOrCreateIdentity(KeyFile(dataDir))
	if err != nil {
		return "", err
	}
	return id.PeerID, nil
}

// Start validates opts, builds the node and runs it in the background until Stop. It fails (and starts nothing)
// when any option is invalid.
func Start(opts Options) (*Node, error) {
	if !nameRe.MatchString(opts.Name) {
		return nil, errors.New("builtin: bad node name")
	}
	if _, err := PeerID(opts.DataDir); err != nil {
		return nil, err
	}
	hb := opts.HeartbeatS
	if hb == 0 {
		hb = 5
	}
	// The node's own JSON form goes through ParseConfig, so every rule a config file meets applies here too.
	raw := map[string]any{
		"node_name": opts.Name, "gateway_url": opts.GatewayURL, "gateway_id": opts.GatewayID,
		"gateway_public_key_hex": opts.GatewayPublicKeyHex, "identity_key_file": KeyFile(opts.DataDir),
		// SECURITY: role tools: the node never asks Ollama, so this placeholder address is never dialled.
		"role": node.RoleTools, "ollama_url": "http://127.0.0.1:11434", "allowed_models": []string{},
		"auto_load": false, "allow_pull": false, "heartbeat_interval_s": hb,
		"workspace_root": filepath.Join(opts.DataDir, "copies"), "sandbox_socket": opts.SandboxSocket,
		// SECURITY: no status listener inside the gateway's process; no master or public-network work (NIST CM-7).
		"status_listen": "", "serve_master": false, "serve_public_network": false,
		"tls": map[string]any{"ca_file": opts.CAFile},
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	cfg, err := node.ParseConfig(data)
	if err != nil {
		return nil, err
	}
	if cfg.SandboxSocket == "" {
		return nil, errors.New("builtin: a sandbox socket is required")
	}
	cfg.EnrollTokenValue = opts.EnrollToken
	n, err := node.NewNode(cfg)
	if err != nil {
		return nil, err
	}
	b := &Node{n: n, done: make(chan int, 1)}
	go func() { b.done <- n.Run(false) }()
	return b, nil
}

// Stop asks the node to stop, waits for its jobs to drain (bounded by the node's shutdown grace) and returns.
// Safe to call more than once.
func (b *Node) Stop() {
	if b == nil {
		return
	}
	b.n.Shutdown()
	if code, ok := <-b.done; ok {
		_ = code
		close(b.done)
	}
}

// PeerIDOf returns the running node's peer id.
func (b *Node) PeerIDOf() string { return b.n.Ident.PeerID }
