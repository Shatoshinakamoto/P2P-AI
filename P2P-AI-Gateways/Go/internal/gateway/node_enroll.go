package gateway

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type nodeEnrollment struct {
	Created      time.Time
	PeerID       string
	PublicKey    []byte
	ClientNonce  []byte
	ServerNonce  []byte
	Token        string
	Capabilities Map
	LastSeen     time.Time
	Node         *Node
}

var nodeEnrollMu sync.Mutex
var nodeEnrolled = map[string]*nodeEnrollment{}

// maxNativeEnrollments bounds the enrollment table so hello floods cannot exhaust memory
// (CWE-770). pendingEnrollTTL drops hellos that never completed auth.
const (
	maxNativeEnrollments = 1024
	pendingEnrollTTL     = 2 * time.Minute
)

// nowFunc is the clock used for enrollment expiry (a variable so tests can pin it).
var nowFunc = time.Now

// pruneEnrollmentsLocked removes hellos that never completed auth within pendingEnrollTTL.
// Caller holds nodeEnrollMu.
func pruneEnrollmentsLocked() {
	cutoff := nowFunc().Add(-pendingEnrollTTL)
	for id, p := range nodeEnrolled {
		if p == nil || (p.Token == "" && p.Created.Before(cutoff)) {
			delete(nodeEnrolled, id)
		}
	}
}

func asStr(m Map, k string) string {
	if m == nil {
		return ""
	}
	v, ok := m[k].(string)
	if !ok {
		return ""
	}
	return v
}

func gatewayOK(w http.ResponseWriter, body any) *apiErr {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	b, err := json.Marshal(body)
	if err != nil {
		return newErr(500, "error encoding response", "server_error")
	}
	_, _ = w.Write(b)
	return nil
}

// nodeHello starts native NODE-SPEC enrollment.
//
// Security: requires the enrollment token, exactly like POST /v1/nodes/register. Without it any
// client could register its own key, pass auth with its own signature, and be routed user
// prompts (CWE-306). Peer ids are validated and the pending table is bounded (CWE-770).
func (g *Gateway) nodeHello(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	if g.Cfg.EnrollToken == "" || !SafeEqual(bearer(r), g.Cfg.EnrollToken) {
		g.fails.Failure(ip)
		return newErr(401, "invalid enrollment token", "unauthenticated")
	}
	b, err := g.readBody(w, r)
	if err != nil {
		return err
	}
	cn, e := hex.DecodeString(strings.TrimSpace(asStr(b, "client_nonce_hex")))
	if e != nil || len(cn) != 32 {
		return newErr(400, "invalid client nonce", "invalid_request")
	}
	ident, ok := b["identity"].(Map)
	if !ok {
		return newErr(400, "missing identity", "invalid_request")
	}
	peer := asStr(ident, "peer_id")
	if !nameRe.MatchString(peer) {
		return newErr(400, "invalid peer id", "invalid_request")
	}
	pubHex := asStr(ident, "public_key_hex")
	pub, e := hex.DecodeString(strings.TrimSpace(pubHex))
	if e != nil || len(pub) != 32 {
		return newErr(400, "invalid public key", "invalid_request")
	}
	sn := make([]byte, 32)
	if _, err := rand.Read(sn); err != nil {
		return newErr(500, "server nonce error", "server_error")
	}
	nodeEnrollMu.Lock()
	defer nodeEnrollMu.Unlock()
	pruneEnrollmentsLocked()
	if _, exists := nodeEnrolled[peer]; !exists && len(nodeEnrolled) >= maxNativeEnrollments {
		e := newErr(503, "native enrollment table is full", "registry_full")
		e.retry = 60
		return e
	}
	nodeEnrolled[peer] = &nodeEnrollment{Created: nowFunc(), PeerID: peer, PublicKey: pub, ClientNonce: cn, ServerNonce: sn}
	return gatewayOK(w, Map{"gateway_id": g.Cfg.GatewayID, "server_nonce_hex": hex.EncodeToString(sn)})
}

func authBytes(cn, sn []byte, gatewayID string) []byte {
	out := append([]byte("P2PNODE-AUTH-V1"), cn...)
	out = append(out, sn...)
	return append(out, gatewayID...)
}

func (g *Gateway) nodeAuth(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	b, err := g.readBody(w, r)
	if err != nil {
		return err
	}
	peer := asStr(b, "peer_id")
	nodeEnrollMu.Lock()
	p, ok := nodeEnrolled[peer]
	nodeEnrollMu.Unlock()
	if !ok {
		g.fails.Failure(ip)
		return newErr(401, "unknown enrollment", "unauthenticated")
	}
	sig, e := hex.DecodeString(strings.TrimSpace(asStr(b, "signature_hex")))
	if e != nil {
		return newErr(400, "invalid signature", "invalid_request")
	}
	if !ed25519.Verify(ed25519.PublicKey(p.PublicKey), authBytes(p.ClientNonce, p.ServerNonce, g.Cfg.GatewayID), sig) {
		g.fails.Failure(ip)
		return newErr(401, "bad signature", "unauthenticated")
	}
	ep := remoteEndpoint(r)
	n := &Node{Name: p.PeerID, Kind: "gpu", VRAMGB: 24, Endpoint: ep, AcceptsGzip: true}
	var token string
	var rerr error
	token, rerr = g.Reg.Register(n)
	if rerr != nil {
		return newErr(503, "registry unavailable", "unavailable")
	}
	p.Node = n
	p.Token = token
	nodeEnrollMu.Lock()
	p.Token = token
	nodeEnrollMu.Unlock()
	g.fails.Success(ip)
	n.Models = g.fetchNodeModels(n)
	return gatewayOK(w, Map{"session_token": token})
}

func nodeEnrollmentByToken(tok string) (*nodeEnrollment, *apiErr) {
	if tok == "" {
		return nil, newErr(401, "missing enrollment token", "unauthenticated")
	}
	nodeEnrollMu.Lock()
	defer nodeEnrollMu.Unlock()
	for _, p := range nodeEnrolled {
		if p != nil && p.Token == tok {
			return p, nil
		}
	}
	return nil, newErr(401, "invalid node token", "unauthenticated")
}

func (g *Gateway) nodeCapabilities(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	tok := strings.TrimSpace(bearer(r))
	p, err := nodeEnrollmentByToken(tok)
	if err != nil {
		g.fails.Failure(ip)
		return err
	}
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	nodeEnrollMu.Lock()
	p.LastSeen = time.Now()
	if p.Capabilities == nil {
		p.Capabilities = b
	}
	if p.Node != nil {
		if models, ok := stringSlice(b, "models"); ok {
			p.Node.Models = models
		}
	}
	nodeEnrollMu.Unlock()
	return gatewayOK(w, Map{"ok": true, "node_id": sha256Hex([]byte(p.PeerID))}) // may not format exact but ok
}

func (g *Gateway) nodeHeartbeat(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	tok := strings.TrimSpace(bearer(r))
	p, err := nodeEnrollmentByToken(tok)
	if err != nil {
		g.fails.Failure(ip)
		return err
	}
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	nodeEnrollMu.Lock()
	p.LastSeen = time.Now()
	if ms, ok := b["models"].([]any); ok {
		models := []string{}
		for _, m := range ms {
			if s, ok := m.(string); ok {
				models = append(models, s)
			}
		}
		if len(models) > 0 {
			p.Capabilities = b
		}
	}
	nodeEnrollMu.Unlock()
	_ = ip
	return gatewayOK(w, Map{"commands": []any{}})
}

func (g *Gateway) nodeEvent(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	tok := strings.TrimSpace(bearer(r))
	if _, err := nodeEnrollmentByToken(tok); err != nil {
		g.fails.Failure(ip)
		return err
	}
	if _, err := g.readBody(w, r); err != nil {
		return err
	}
	return gatewayOK(w, Map{"ok": true})
}

func (g *Gateway) nodeCommandResult(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	tok := strings.TrimSpace(bearer(r))
	if _, err := nodeEnrollmentByToken(tok); err != nil {
		g.fails.Failure(ip)
		return err
	}
	if _, err := g.readBody(w, r); err != nil {
		return err
	}
	return gatewayOK(w, Map{"ok": true})
}

func remoteEndpoint(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, "8081")
}

func stringSlice(m Map, key string) ([]string, bool) {
	if m == nil {
		return nil, false
	}
	v, ok := m[key]
	if !ok {
		return nil, false
	}
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out, true
	case []string:
		return x, true
	default:
		return nil, false
	}
}

func (g *Gateway) fetchNodeModels(n *Node) []string {
	if n == nil || n.Endpoint == "" {
		return nil
	}
	resp, err := g.client.Get(strings.TrimRight(n.Endpoint, "/") + "/api/tags")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil
	}
	var body struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return nil
	}
	out := make([]string, 0, len(body.Models))
	for _, m := range body.Models {
		if m.Name != "" {
			out = append(out, m.Name)
		}
	}
	return out
}
