package main

// relaycmds.go: the phase 1 subcommands of p2preach (ADR-026): relay, serve and dial.
//
//	p2preach relay --name relay.example.org --cert cert.pem --key key.pem [--listen :8443] [--allow-ids file]
//	               [--max-gateways 256] [--dials-per-min 120]
//	    Runs a relay (an opt-in role of a public gateway or hub, decision Q5).
//	p2preach serve --relay https://relay.example.org/ --key-file /data/discovery-key --forward 8090=gateway:8090
//	               [--ca ca.pem] [--max-conns 64] [--allow-private-relay]
//	    Gateway side: holds a tunnel to the relay and forwards dialers to the listed local ports only.
//	p2preach dial --relay https://relay.example.org/[,...] --to <gateway id>.reach.p2p-ai.invalid:8090
//	              [--listen 127.0.0.1:18090] [--ca ca.pem] [--allow-private-relay]
//	    Node side: a loopback listener whose every connection is carried to the gateway through a relay.
//
// Security: every flag fails closed (NIST CM-6); TLS verification to relays is always on and cannot be turned off
// (CWE-295); the key file is only read, never created (the gateway owns it); the dial listener binds loopback only,
// so it is not an open relay for the LAN (CWE-441); logs carry gateway ids, ports and counts, never addresses
// (CWE-532).

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"github.com/quic-go/quic-go"
	"syscall"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/reach"
)

// validHostName checks a lower-case DNS host name for --name (letters, digits, hyphens and dots, 1-253
// characters, not a relay name), so the signed relay name is unambiguous (CWE-20).
func validHostName(h string) bool {
	if h == "" || len(h) > 253 || strings.HasSuffix(h, reach.ReachSuffix) {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func relayCmd(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("relay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", ":8443", "TCP address to accept gateways and dialers on")
	name := fs.String("name", "", "this relay's public host name (must match the certificate)")
	certFile := fs.String("cert", "", "PEM certificate chain for --name")
	keyFile := fs.String("key", "", "PEM private key of the certificate")
	allowFile := fs.String("allow-ids", "", "file of gateway ids (40 hex, one per line) that may register; empty = any")
	maxGW := fs.Int("max-gateways", 256, "registered gateways at once, 1-10000")
	dpm := fs.Int("dials-per-min", 120, "dials per minute per source /24 or /56, 1-6000")
	stun := fs.Bool("stun", true, "also answer STUN Binding on the same port over UDP (for hole punching, phase 2)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return 2
	}
	n := strings.ToLower(strings.TrimSpace(*name))
	if !validHostName(n) || *certFile == "" || *keyFile == "" || *maxGW < 1 || *maxGW > 10000 || *dpm < 1 || *dpm > 6000 {
		fmt.Fprintln(stderr, "p2preach: relay needs --name (a host name), --cert and --key; limits in range")
		return 2
	}
	cert, err := tls.LoadX509KeyPair(*certFile, *keyFile)
	if err != nil {
		fmt.Fprintln(stderr, "p2preach: cannot load the certificate or key")
		return 2
	}
	var allow map[string]bool
	if *allowFile != "" {
		if allow, err = loadAllowIDs(*allowFile); err != nil {
			fmt.Fprintln(stderr, "p2preach: --allow-ids:", err)
			return 2
		}
	}
	r, err := reach.NewRelay(reach.RelayConfig{Name: n, TLS: &tls.Config{Certificates: []tls.Certificate{cert}},
		MaxGateways: *maxGW, DialsPerMin: *dpm, AllowIDs: allow})
	if err != nil {
		fmt.Fprintln(stderr, "p2preach:", err)
		return 2
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		fmt.Fprintln(stderr, "p2preach: cannot listen:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.SetOutput(stderr)
	if *stun {
		// SECURITY: the responder answers only well-formed Binding requests, at most 2.2x their size, within per-source
		// and global budgets (CWE-406, CWE-400); see internal/reach/responder.go.
		pc, err := net.ListenPacket("udp", *listen)
		if err != nil {
			fmt.Fprintln(stderr, "p2preach: cannot listen for STUN (use --stun=false to turn it off):", err)
			return 1
		}
		defer pc.Close()
		go func() { _ = reach.NewResponder(reach.ResponderConfig{}).Serve(ctx, pc) }()
	}
	log.Printf("p2preach %s: relay %s on %s (STUN %v)", version, n, ln.Addr(), *stun)
	if err := r.Serve(ctx, ln); err != nil && !errors.Is(err, net.ErrClosed) {
		fmt.Fprintln(stderr, "p2preach:", err)
		return 1
	}
	return 0
}

// loadAllowIDs reads gateway ids, one per line; '#' starts a comment. Any other line is an error (fail closed).
func loadAllowIDs(path string) (map[string]bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read file")
	}
	if len(b) > 1<<20 {
		return nil, errors.New("file too large")
	}
	out := map[string]bool{}
	for i, line := range strings.Split(string(b), "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if _, ok := reach.ParseRelayName(line + reach.ReachSuffix); !ok {
			return nil, fmt.Errorf("line %d is not a 40-hex gateway id", i+1)
		}
		out[line] = true
	}
	if len(out) == 0 {
		return nil, errors.New("no gateway id in file")
	}
	return out, nil
}

// loadRoots returns the CA pool of --ca, or nil (system roots) when it is empty.
func loadRoots(caFile string) (*x509.CertPool, error) {
	if caFile == "" {
		return nil, nil
	}
	return reach.LoadCAFile(caFile)
}

// parseForward reads "PORT=HOST:PORT[,PORT=HOST:PORT...]", 1 to 8 entries.
func parseForward(text string) (map[int]string, error) {
	out := map[int]string{}
	for _, e := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' }) {
		p, target, ok := strings.Cut(e, "=")
		port, err := strconv.Atoi(p)
		if !ok || err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != p {
			return nil, fmt.Errorf("bad entry %q", e)
		}
		host, tp, err := net.SplitHostPort(target)
		tport, perr := strconv.Atoi(tp)
		if err != nil || host == "" || perr != nil || tport < 1 || tport > 65535 {
			return nil, fmt.Errorf("bad target in %q", e)
		}
		if _, dup := out[port]; dup {
			return nil, fmt.Errorf("port %d listed twice", port)
		}
		out[port] = target
	}
	if len(out) == 0 || len(out) > 8 {
		return nil, errors.New("1 to 8 entries")
	}
	return out, nil
}

func serveCmd(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	relayURL := fs.String("relay", "", "https URL of the relay")
	keyFile := fs.String("key-file", "", "the gateway's discovery key (64 hex seed); read only")
	forward := fs.String("forward", "", "PORT=HOST:PORT entries that dialers may reach, 1-8")
	caFile := fs.String("ca", "", "PEM CA bundle for the relay; default the system roots")
	maxConns := fs.Int("max-conns", 64, "forwarded connections at once, 1-1024")
	allowPrivate := fs.Bool("allow-private-relay", false, "allow a relay on a private or loopback address (LAN, tests)")
	punch := fs.Bool("punch", true, "offer a direct QUIC path to dialers through both NATs (phase 2); relay stays the fallback")
	punchBind := fs.String("punch-bind", ":0", "UDP address for STUN and QUIC (phase 2)")
	connect := fs.String("connect", "", "HOST:PORT to connect to instead of the URL's own (split DNS, tests); "+
		"TLS and the registration still use the URL's name")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return 2
	}
	ep, err := reach.ParseRelayURL(*relayURL, *allowPrivate)
	if err != nil {
		fmt.Fprintln(stderr, "p2preach: --relay:", err)
		return 2
	}
	if *connect != "" {
		// SECURITY: only where to connect changes; the certificate is still checked for the URL's name and the
		// signed registration still names it, so a wrong address fails closed (CWE-295). The address passes the
		// same private-address rule as the URL (CWE-918).
		cep, cerr := reach.ParseRelayURL("https://"+*connect+"/", *allowPrivate)
		if cerr != nil || !strings.Contains(*connect, ":") {
			fmt.Fprintln(stderr, "p2preach: --connect: want HOST:PORT", cerr)
			return 2
		}
		ep.Addr = cep.Addr
	}
	fw, err := parseForward(*forward)
	if err != nil {
		fmt.Fprintln(stderr, "p2preach: --forward:", err)
		return 2
	}
	if *maxConns < 1 || *maxConns > 1024 {
		fmt.Fprintln(stderr, "p2preach: --max-conns must be 1-1024")
		return 2
	}
	key, err := reach.LoadSeedKey(*keyFile)
	if err != nil {
		fmt.Fprintln(stderr, "p2preach: --key-file:", err)
		return 2
	}
	roots, err := loadRoots(*caFile)
	if err != nil {
		fmt.Fprintln(stderr, "p2preach: --ca:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.SetOutput(stderr)
	id := reach.GatewayIDOf(key.Public().(ed25519.PublicKey))
	log.Printf("p2preach %s: serving gateway %s through relay %s (nodes dial %s)", version, id, ep.Name, reach.RelayName(id))
	if err := reach.RunTunnel(ctx, reach.TunnelConfig{RelayAddr: ep.Addr, RelayName: ep.Name, RootCAs: roots, Key: key,
		Forward: fw, MaxConns: *maxConns, Punch: *punch, PunchBind: *punchBind}); err != nil {
		fmt.Fprintln(stderr, "p2preach:", err)
		return 2
	}
	return 0
}

func dialCmd(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("dial", flag.ContinueOnError)
	fs.SetOutput(stderr)
	relays := fs.String("relay", "", "https URLs of the gateway's relays, 1-4, comma separated")
	to := fs.String("to", "", "<gateway id>.reach.p2p-ai.invalid:<port>")
	listen := fs.String("listen", "127.0.0.1:18090", "loopback address to accept local connections on")
	caFile := fs.String("ca", "", "PEM CA bundle for the relays; default the system roots")
	allowPrivate := fs.Bool("allow-private-relay", false, "allow relays on private or loopback addresses (LAN, tests)")
	punch := fs.Bool("punch", true, "try a direct QUIC path through both NATs after the first relayed connection (phase 2)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return 2
	}
	d := &reach.Dialer{Punch: *punch, Logf: log.Printf}
	entries := strings.FieldsFunc(*relays, func(r rune) bool { return r == ',' || r == ' ' })
	if len(entries) == 0 || len(entries) > 4 {
		fmt.Fprintln(stderr, "p2preach: --relay needs 1 to 4 URLs")
		return 2
	}
	for _, e := range entries {
		ep, err := reach.ParseRelayURL(e, *allowPrivate)
		if err != nil {
			fmt.Fprintln(stderr, "p2preach: --relay:", err)
			return 2
		}
		d.Relays = append(d.Relays, ep)
	}
	host, portText, err := net.SplitHostPort(*to)
	_, isReach := reach.ParseRelayName(host)
	if port, perr := strconv.Atoi(portText); err != nil || !isReach || perr != nil || port < 1 || port > 65535 {
		fmt.Fprintln(stderr, "p2preach: --to must be <gateway id>.reach.p2p-ai.invalid:<port>")
		return 2
	}
	// SECURITY: loopback only, so the forwarder is not a relay for the LAN (CWE-441).
	lap, err := netip.ParseAddrPort(*listen)
	if err != nil || !lap.Addr().IsLoopback() {
		fmt.Fprintln(stderr, "p2preach: --listen must be a loopback address and port")
		return 2
	}
	if d.RootCAs, err = loadRoots(*caFile); err != nil {
		fmt.Fprintln(stderr, "p2preach: --ca:", err)
		return 2
	}
	ln, err := net.Listen("tcp", lap.String())
	if err != nil {
		fmt.Fprintln(stderr, "p2preach: cannot listen:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); _ = ln.Close() }()
	log.SetOutput(stderr)
	log.Printf("p2preach %s: %s reaches %s (connect with TLS server name %s)", version, ln.Addr(), *to, host)
	sem := make(chan struct{}, 64) // SECURITY: local connections at once (CWE-770)
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return 0
			}
			fmt.Fprintln(stderr, "p2preach:", err)
			return 1
		}
		select {
		case sem <- struct{}{}:
		default:
			_ = c.Close()
			continue
		}
		go func() {
			defer func() { <-sem }()
			defer c.Close()
			start := time.Now()
			rc, err := d.DialContext(ctx, *to)
			if err != nil {
				log.Printf("p2preach dial outcome=failed err=%q", err.Error())
				return
			}
			defer rc.Close()
			path := "relay"
			if _, ok := rc.(interface{ StreamID() quic.StreamID }); ok {
				path = "quic"
			}
			up, down := reach.Splice(c, rc, 5*time.Minute)
			log.Printf("p2preach dial outcome=ok path=%s bytes_up=%d bytes_down=%d ms=%d", path, up, down, time.Since(start).Milliseconds())
		}()
	}
}

// keygenCmd creates (or reads) the agent's own key and prints its gateway id, then its relay name.
//
//	p2preach keygen --out FILE
//
// Used by deploy/volunteer/setup.sh for a gateway behind NAT: the id goes into the gateway certificate and the
// join files. Security: never overwrites a key (O_EXCL); prints only public values (CWE-532).
func keygenCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "", "key file to create, or to read when it exists (64 hex seed, mode 0600)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *out == "" {
		fmt.Fprintln(stderr, "p2preach: keygen needs --out FILE")
		return 2
	}
	key, created, err := reach.LoadOrCreateSeedKey(*out)
	if err != nil {
		fmt.Fprintln(stderr, "p2preach: keygen:", err)
		return 1
	}
	id := reach.GatewayIDOf(key.Public().(ed25519.PublicKey))
	if created {
		fmt.Fprintln(stderr, "p2preach: created a new key")
	}
	fmt.Fprintln(stdout, id)
	fmt.Fprintln(stdout, reach.RelayName(id))
	return 0
}
