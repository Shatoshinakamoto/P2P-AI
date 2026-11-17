// Command p2pegress is the egress proxy of a volunteer node's internet tools
// (docs/features/egress-proxy.md, docs/commands/p2pegress.md).
//
// It is the only container of the node that has both the internal network of the web runner and
// a way out. It lets the web runner reach the public internet on ports 80 and 443 and refuses
// the volunteer's LAN, the host, other containers and cloud metadata addresses.
//
// Usage: p2pegress [--check] [--healthcheck] [--version]
//
// Configuration is read from the environment (trust boundary: the volunteer who runs the node):
//
//	P2P_EGRESS_MODE            docs | open | gateway | socket (required; there is no default, so the volunteer chooses)
//	P2P_EGRESS_LISTEN          listen address (default :3128)
//	P2P_EGRESS_ALLOW_HOSTS     mode docs: hosts added to the built-in list (comma or space separated;
//	                           `.example.org` also covers every name below it)
//	P2P_EGRESS_ALLOW_DEFAULTS  mode docs: 1 (default) keeps the built-in list, 0 uses only ALLOW_HOSTS
//	P2P_EGRESS_BLOCK_HOSTS     both modes: hosts that are always refused
//	P2P_EGRESS_RATE_PER_MIN    new requests and tunnels per minute, 1-6000 (default 60)
//	P2P_EGRESS_MAX_MB_PER_DAY  megabytes in both directions per UTC day, 1-102400 (default 500)
//	P2P_EGRESS_MAX_CONNS       requests and tunnels at the same time, 1-256 (default 32)
//	P2P_EGRESS_MAX_CONN_S      seconds one request or tunnel may live, 5-14400 (default 120; the Windows VM's
//	                           first download sets 14400, docs/features/volunteer-windows-vm.md)
//
// Mode gateway (added 2026-11-12) runs the gateway relay instead (internal/egress/relay.go): CONNECT tunnels
// to the node's gateway and nothing else, for the all-in-one stack's remote mode. It reads:
//
//	P2P_EGRESS_GATEWAY_TARGETS        host:port of the gateway's node port, 1-8 entries (required)
//	P2P_EGRESS_GATEWAY_ALLOW_PRIVATE  1 lets a target be on a private address (a gateway on the LAN or on
//	                                  this host's Docker bridge); default 0 (public addresses only)
//	P2P_EGRESS_RATE_PER_MIN           new tunnels per minute, 1-6000 (default 120 in this mode)
//	P2P_EGRESS_MAX_CONNS              tunnels at the same time, 1-256 (default 16 in this mode)
//	P2P_EGRESS_IDLE_S                 seconds a tunnel may stay silent before it is closed, 30-3600 (default 300)
//	P2P_EGRESS_LISTEN                 as above
//	P2P_EGRESS_REACH_RELAYS           1-4 https relay URLs (ADR-026 phase 1). A target named
//	                                  <gateway id>.reach.p2p-ai.invalid:<port> is then reached through these relays
//	                                  (a gateway behind NAT with no port forwarding); default empty (off)
//	P2P_EGRESS_REACH_CA               optional PEM file of CAs for the relays; default the system roots
//	P2P_EGRESS_REACH_RENDEZVOUS       0-4 https rendezvous URLs (ADR-026 phase 3b): punch signaling over HTTPS, tried
//	                                  after the relays, or the only signaling when no relay is set (then
//	                                  P2P_EGRESS_REACH_STUN is required and the punched QUIC path is the only path)
//	P2P_EGRESS_REACH_STUN             0-4 extra STUN servers HOST:PORT; the relays also answer STUN
//
// Mode socket (added 2026-11-12) runs the socket bridge instead (internal/egress/bridge.go, socket.go): a Unix
// socket shared with a node, every connection carried to one private host:port, the Windows runner in the VM of the
// "with Windows" release. It reads P2P_EGRESS_SOCKET, P2P_EGRESS_SOCKET_TARGET, P2P_EGRESS_RATE_PER_MIN (default
// 120), P2P_EGRESS_MAX_CONNS (1-64, default 8) and P2P_EGRESS_IDLE_S (60-7200, default 3900); --healthcheck checks
// that the socket exists.
//
// Exit codes: 0 clean stop, --check ok or --healthcheck ok; 1 runtime failure or an unhealthy
// proxy; 2 invalid configuration or running as root.
//
// Security: fails closed on every setting (an unknown mode, a host entry that does not parse or a
// limit out of range stops the start, NIST CM-6); never runs as root (CWE-250); has no secrets;
// logs host names only (CWE-532). The address rules live in internal/egress.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/egress"
	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/reach"
)

const version = "0.1.0"

// maxConnSeconds is the highest P2P_EGRESS_MAX_CONN_S: 4 hours.
const maxConnSeconds = 14400

// envInt reads an integer setting inside [lo, hi]; an empty value gives def.
// SECURITY: a value out of range is an error, never silently clamped (fail closed, CWE-20).
func envInt(name string, def, lo, hi int) (int, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", name, lo, hi)
	}
	return n, nil
}

// listenAddr reads P2P_EGRESS_LISTEN (default :3128).
func listenAddr() (string, error) {
	listen := strings.TrimSpace(os.Getenv("P2P_EGRESS_LISTEN"))
	if listen == "" {
		listen = ":3128"
	}
	if _, port, err := net.SplitHostPort(listen); err != nil || port == "" {
		return "", errors.New("P2P_EGRESS_LISTEN must be host:port or :port")
	}
	return listen, nil
}

// loadRelayConfig builds the gateway relay's configuration (mode gateway) from the environment.
// SECURITY: every setting fails closed (NIST CM-6); the private-address switch takes only 0 or 1.
func loadRelayConfig() (egress.RelayConfig, string, error) {
	var cfg egress.RelayConfig
	var err error
	if cfg.Targets, err = egress.ParseRelayTargets(os.Getenv("P2P_EGRESS_GATEWAY_TARGETS")); err != nil {
		return cfg, "", fmt.Errorf("P2P_EGRESS_GATEWAY_TARGETS: %w", err)
	}
	switch strings.TrimSpace(os.Getenv("P2P_EGRESS_GATEWAY_ALLOW_PRIVATE")) {
	case "", "0":
	case "1":
		cfg.AllowPrivate = true
	default:
		return cfg, "", errors.New("P2P_EGRESS_GATEWAY_ALLOW_PRIVATE must be 0 or 1")
	}
	if cfg.RatePerMinute, err = envInt("P2P_EGRESS_RATE_PER_MIN", 120, 1, 6000); err != nil {
		return cfg, "", err
	}
	if cfg.MaxConns, err = envInt("P2P_EGRESS_MAX_CONNS", 16, 1, 256); err != nil {
		return cfg, "", err
	}
	idle, err := envInt("P2P_EGRESS_IDLE_S", 300, 30, 3600)
	if err != nil {
		return cfg, "", err
	}
	cfg.IdleTimeout = time.Duration(idle) * time.Second
	if cfg.ReachDial, err = loadReachDial(cfg.AllowPrivate); err != nil {
		return cfg, "", err
	}
	listen, err := listenAddr()
	return cfg, listen, err
}

// loadReachDial builds the relay dialer of mode gateway from P2P_EGRESS_REACH_RELAYS and P2P_EGRESS_REACH_CA, or
// returns nil when no relay is configured.
//
// Security: https relay URLs only, at most 4, private relay addresses only with the private-address switch
// (CWE-918); the CA file is read once at start and certificate checks are always on (CWE-295).
func loadReachDial(allowPrivate bool) (func(context.Context, string) (net.Conn, error), error) {
	text := strings.TrimSpace(os.Getenv("P2P_EGRESS_REACH_RELAYS"))
	rvText := strings.TrimSpace(os.Getenv("P2P_EGRESS_REACH_RENDEZVOUS"))
	if text == "" && rvText == "" {
		return nil, nil
	}
	entries := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' })
	if len(entries) > 4 {
		return nil, errors.New("P2P_EGRESS_REACH_RELAYS: at most 4 relays")
	}
	// Phase 2: a direct QUIC path through both NATs after the first relayed connection, on unless
	// P2P_EGRESS_REACH_PUNCH=0 (for example where UDP is blocked and the attempts only add log lines).
	punch := strings.TrimSpace(os.Getenv("P2P_EGRESS_REACH_PUNCH"))
	if punch != "" && punch != "0" && punch != "1" {
		return nil, errors.New("P2P_EGRESS_REACH_PUNCH must be 0 or 1")
	}
	d := &reach.Dialer{Punch: punch != "0", Logf: log.Printf}
	for _, e := range entries {
		ep, err := reach.ParseRelayURL(e, allowPrivate)
		if err != nil {
			return nil, fmt.Errorf("P2P_EGRESS_REACH_RELAYS: %w", err)
		}
		d.Relays = append(d.Relays, ep)
	}
	// Phase 3b: rendezvous URLs (https only, same private-address rule as the relays, CWE-918) and STUN servers.
	rvs := strings.FieldsFunc(rvText, func(r rune) bool { return r == ',' || r == ' ' })
	if len(rvs) > 4 {
		return nil, errors.New("P2P_EGRESS_REACH_RENDEZVOUS: at most 4 URLs")
	}
	for _, e := range rvs {
		ep, err := reach.ParseRendezvousURL(e, allowPrivate)
		if err != nil {
			return nil, fmt.Errorf("P2P_EGRESS_REACH_RENDEZVOUS: %w", err)
		}
		d.Rendezvous = append(d.Rendezvous, ep)
	}
	stun := strings.FieldsFunc(strings.TrimSpace(os.Getenv("P2P_EGRESS_REACH_STUN")), func(r rune) bool { return r == ',' || r == ' ' })
	if len(stun) > 4 {
		return nil, errors.New("P2P_EGRESS_REACH_STUN: at most 4 servers")
	}
	for _, e := range stun {
		// SECURITY: HOST:PORT with a port in range; a STUN answer only ever becomes this proxy's own candidate (CWE-20).
		h, p, err := net.SplitHostPort(e)
		n, perr := strconv.Atoi(p)
		if err != nil || h == "" || perr != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("P2P_EGRESS_REACH_STUN: bad server %q (want HOST:PORT)", e)
		}
	}
	d.STUN = stun
	if len(rvs) > 0 && !d.Punch {
		return nil, errors.New("P2P_EGRESS_REACH_RENDEZVOUS carries punch signaling only, so it needs P2P_EGRESS_REACH_PUNCH=1")
	}
	if len(d.Relays) == 0 && len(stun) == 0 {
		return nil, errors.New("P2P_EGRESS_REACH_STUN is required when P2P_EGRESS_REACH_RELAYS is empty")
	}
	if caFile := strings.TrimSpace(os.Getenv("P2P_EGRESS_REACH_CA")); caFile != "" {
		pool, err := reach.LoadCAFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("P2P_EGRESS_REACH_CA: %w", err)
		}
		d.RootCAs = pool
	}
	return d.DialContext, nil
}

// loadConfig builds the proxy configuration and the listen address from the environment.
func loadConfig() (egress.Config, string, error) {
	var cfg egress.Config
	mode := egress.Mode(strings.TrimSpace(os.Getenv("P2P_EGRESS_MODE")))
	if mode != egress.ModeDocs && mode != egress.ModeOpen {
		return cfg, "", errors.New("P2P_EGRESS_MODE must be docs, open, gateway or socket")
	}
	cfg.Policy.Mode = mode
	allowText := os.Getenv("P2P_EGRESS_ALLOW_HOSTS")
	switch strings.TrimSpace(os.Getenv("P2P_EGRESS_ALLOW_DEFAULTS")) {
	case "", "1":
		allowText = egress.DefaultDocsHosts + " " + allowText
	case "0":
	default:
		return cfg, "", errors.New("P2P_EGRESS_ALLOW_DEFAULTS must be 0 or 1")
	}
	var err error
	if cfg.Policy.Allow, err = egress.ParseHostList(allowText); err != nil {
		return cfg, "", fmt.Errorf("P2P_EGRESS_ALLOW_HOSTS: %w", err)
	}
	if cfg.Policy.Block, err = egress.ParseHostList(os.Getenv("P2P_EGRESS_BLOCK_HOSTS")); err != nil {
		return cfg, "", fmt.Errorf("P2P_EGRESS_BLOCK_HOSTS: %w", err)
	}
	if cfg.RatePerMinute, err = envInt("P2P_EGRESS_RATE_PER_MIN", 60, 1, 6000); err != nil {
		return cfg, "", err
	}
	mb, err := envInt("P2P_EGRESS_MAX_MB_PER_DAY", 500, 1, 102400)
	if err != nil {
		return cfg, "", err
	}
	cfg.MaxBytesPerDay = int64(mb) << 20
	if cfg.MaxConns, err = envInt("P2P_EGRESS_MAX_CONNS", 32, 1, 256); err != nil {
		return cfg, "", err
	}
	// The ceiling was 900 s until 2026-11-12. The Windows VM's one-time download (5-8 GB from Microsoft through its own
	// proxy instance, compose.windows.yml) needs hours on a slow line, so the ceiling is 4 h. The default stays
	// 120 s, and the daily byte budget still bounds what any tunnel can move (CWE-400).
	secs, err := envInt("P2P_EGRESS_MAX_CONN_S", 120, 5, maxConnSeconds)
	if err != nil {
		return cfg, "", err
	}
	cfg.MaxConnTime = time.Duration(secs) * time.Second
	listen, err := listenAddr()
	return cfg, listen, err
}

// healthcheck asks the running proxy for /healthz on the loopback address. The image has no shell
// and no curl, so the binary checks itself (used by the compose healthcheck).
func healthcheck(listen string) error {
	_, port, _ := net.SplitHostPort(listen)
	c := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

func main() {
	check := flag.Bool("check", false, "validate the configuration and exit")
	health := flag.Bool("healthcheck", false, "ask the running proxy for /healthz and exit 0 or 1")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	log.SetFlags(log.LstdFlags | log.LUTC)
	if *showVersion {
		fmt.Println("p2pegress " + version)
		return
	}
	// Mode socket (the bridge to the Windows runner, socket.go) has its own settings, listener and health check.
	if egress.Mode(strings.TrimSpace(os.Getenv("P2P_EGRESS_MODE"))) == egress.ModeSocket {
		os.Exit(runSocket(*check, *health))
	}
	gatewayMode := egress.Mode(strings.TrimSpace(os.Getenv("P2P_EGRESS_MODE"))) == egress.ModeGateway
	var (
		cfg    egress.Config
		relay  egress.RelayConfig
		listen string
		err    error
	)
	if gatewayMode {
		relay, listen, err = loadRelayConfig()
	} else {
		cfg, listen, err = loadConfig()
	}
	if err != nil {
		log.Printf("p2pegress: configuration: %v", err)
		os.Exit(2)
	}
	if *health {
		if err := healthcheck(listen); err != nil {
			os.Exit(1)
		}
		return
	}
	// SECURITY: the proxy needs no privilege (it listens above port 1024), so root is refused
	// (CWE-250, CIS Docker 4.1). On Windows Geteuid returns -1.
	if os.Geteuid() == 0 {
		log.Printf("p2pegress: refusing to run as root")
		os.Exit(2)
	}
	var handler http.Handler
	if gatewayMode {
		handler, err = egress.NewRelay(relay)
	} else {
		handler, err = egress.New(cfg)
	}
	if err != nil {
		log.Printf("p2pegress: configuration: %v", err)
		os.Exit(2)
	}
	if *check {
		if gatewayMode {
			fmt.Printf("p2pegress: configuration ok (mode gateway, %d targets, private addresses %v)\n",
				len(relay.Targets), relay.AllowPrivate)
		} else {
			fmt.Printf("p2pegress: configuration ok (mode %s, %d allowed, %d blocked)\n",
				cfg.Policy.Mode, cfg.Policy.Allow.Len(), cfg.Policy.Block.Len())
		}
		return
	}
	srv := &http.Server{
		Addr:    listen,
		Handler: handler,
		// SECURITY: bounded request headers and slow-client timeouts (CWE-400, slowloris).
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	if gatewayMode {
		names := make([]string, 0, len(relay.Targets))
		for _, t := range relay.Targets {
			names = append(names, t.String())
		}
		// The targets are the volunteer's own validated settings, so they may be logged (CWE-117).
		log.Printf("p2pegress %s: listening on %s, mode gateway, targets %s, private addresses %v",
			version, listen, strings.Join(names, ","), relay.AllowPrivate)
	} else {
		allowed := "every public host"
		if cfg.Policy.Mode == egress.ModeDocs {
			allowed = strconv.Itoa(cfg.Policy.Allow.Len()) + " allowed hosts"
		}
		log.Printf("p2pegress %s: listening on %s, mode %s, %s, %d blocked hosts",
			version, listen, cfg.Policy.Mode, allowed, cfg.Policy.Block.Len())
	}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("p2pegress: %v", err)
		os.Exit(1)
	}
}
