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
//	P2P_EGRESS_MODE            docs | open (required; there is no default, so the volunteer chooses)
//	P2P_EGRESS_LISTEN          listen address (default :3128)
//	P2P_EGRESS_ALLOW_HOSTS     mode docs: hosts added to the built-in list (comma or space separated;
//	                           `.example.org` also covers every name below it)
//	P2P_EGRESS_ALLOW_DEFAULTS  mode docs: 1 (default) keeps the built-in list, 0 uses only ALLOW_HOSTS
//	P2P_EGRESS_BLOCK_HOSTS     both modes: hosts that are always refused
//	P2P_EGRESS_RATE_PER_MIN    new requests and tunnels per minute, 1-6000 (default 60)
//	P2P_EGRESS_MAX_MB_PER_DAY  megabytes in both directions per UTC day, 1-102400 (default 500)
//	P2P_EGRESS_MAX_CONNS       requests and tunnels at the same time, 1-256 (default 32)
//	P2P_EGRESS_MAX_CONN_S      seconds one request or tunnel may live, 5-900 (default 120)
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
)

const version = "0.1.0"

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

// loadConfig builds the proxy configuration and the listen address from the environment.
func loadConfig() (egress.Config, string, error) {
	var cfg egress.Config
	mode := egress.Mode(strings.TrimSpace(os.Getenv("P2P_EGRESS_MODE")))
	if mode != egress.ModeDocs && mode != egress.ModeOpen {
		return cfg, "", errors.New("P2P_EGRESS_MODE must be docs or open")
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
	secs, err := envInt("P2P_EGRESS_MAX_CONN_S", 120, 5, 900)
	if err != nil {
		return cfg, "", err
	}
	cfg.MaxConnTime = time.Duration(secs) * time.Second
	listen := strings.TrimSpace(os.Getenv("P2P_EGRESS_LISTEN"))
	if listen == "" {
		listen = ":3128"
	}
	if _, port, err := net.SplitHostPort(listen); err != nil || port == "" {
		return cfg, "", errors.New("P2P_EGRESS_LISTEN must be host:port or :port")
	}
	return cfg, listen, nil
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
	cfg, listen, err := loadConfig()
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
	proxy, err := egress.New(cfg)
	if err != nil {
		log.Printf("p2pegress: configuration: %v", err)
		os.Exit(2)
	}
	if *check {
		fmt.Printf("p2pegress: configuration ok (mode %s, %d allowed, %d blocked)\n",
			cfg.Policy.Mode, cfg.Policy.Allow.Len(), cfg.Policy.Block.Len())
		return
	}
	srv := &http.Server{
		Addr:    listen,
		Handler: proxy,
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
	allowed := "every public host"
	if cfg.Policy.Mode == egress.ModeDocs {
		allowed = strconv.Itoa(cfg.Policy.Allow.Len()) + " allowed hosts"
	}
	log.Printf("p2pegress %s: listening on %s, mode %s, %s, %d blocked hosts",
		version, listen, cfg.Policy.Mode, allowed, cfg.Policy.Block.Len())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("p2pegress: %v", err)
		os.Exit(1)
	}
}
