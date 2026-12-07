//go:build linux

// Command p2pweb is the web runner of a volunteer node (docs/features/web-fetch.md,
// docs/features/web-browse.md, docs/commands/p2pweb.md). It runs in its own container, attached
// only to an internal Docker network, and serves gateway-signed web_fetch commands (and, in the
// browser image, web_browse commands), forwarded by the node, on a Unix socket. Every page it
// fetches or opens goes through the egress proxy (p2pegress).
//
// Usage: p2pweb [--check] [--healthcheck] [--version]
//
//	p2pweb --native-host [--check]   (a desktop without containers, ADR-057 NB7: see native.go)
//
// Configuration is read from the environment (trust boundary: the volunteer who runs the node):
//
//	P2P_WEB_GATEWAY_ID           the gateway's GATEWAY_ID (required)
//	P2P_WEB_GATEWAY_PUBKEY_FILE  file with the gateway's node-command public key, 64 hex (required)
//	P2P_WEB_PROXY                host:port of the egress proxy, for example egress:3128 (required)
//	P2P_WEB_SOCKET               Unix socket path (default /run/p2p-web/web.sock)
//	P2P_WEB_MAX_BODY_BYTES       bytes read of one answer, 65536-8388608 (default 2097152)
//	P2P_WEB_MAX_TEXT_BYTES       bytes of text returned, 4096-1048576 (default 204800)
//	P2P_WEB_TIMEOUT_S            seconds for one fetch with its redirects, 5-60 (default 20)
//	P2P_WEB_MAX_CONCURRENT       fetches at the same time, 1-16 (default 4)
//	P2P_WEB_ALLOW_DIRECT         0 (default) | 1  -- 1 is INSECURE, DEV ONLY: start although the
//	                             container has a default route
//	P2P_WEB_BROWSER              0 (default) | 1  -- serve web_browse with Playwright MCP; needs the
//	                             browser image (deploy/Dockerfile.web --target browser)
//	P2P_WEB_BROWSER_TIMEOUT_S    seconds for one browser job, 20-120 (default 60)
//	P2P_WEB_BROWSER_MAX_CONCURRENT  browser jobs at the same time, 1-4 (default 1)
//
// The browser's files are fixed paths of the browser image (browserNode, browserMCP,
// browserChromium); they are not settings, so nothing in the environment can point the runner
// at another program (CWE-427).
//
// Exit codes: 0 clean stop, --check ok or --healthcheck ok; 1 runtime failure or an unhealthy
// runner; 2 invalid configuration or an unsafe environment (root, a default route).
//
// Security: fails closed on every setting (NIST CM-6); never runs as root (CWE-250); refuses to
// start with a route of its own to the outside (NIST SC-7); verifies every command's gateway
// signature itself (CWE-345); dials the proxy and nothing else (CWE-918); holds no secret (the
// gateway's key is public); logs host names only (CWE-532).
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/webbroker"
	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/webrunner"
)

// Fixed paths of the browser image (deploy/Dockerfile.web, target browser).
const (
	browserNode = "/usr/local/bin/node"
	browserMCP  = "/opt/playwright-mcp/node_modules/@playwright/mcp/cli.js"
	// The Chromium binary itself, not Debian's /usr/bin/chromium wrapper: the wrapper sources
	// /etc/chromium.d, which turns on Google API services (sign-in, component updates) that
	// would call Google from the volunteer's connection on every job (privacy; NIST CM-7).
	browserChromium = "/usr/lib/chromium/chromium"
)

var (
	gatewayIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	// proxyRe is the only form of P2P_WEB_PROXY: a host name (or service name) and a port (CWE-20).
	proxyRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?:[0-9]{1,5}$`)
)

// envInt reads an integer setting inside [lo, hi]; an empty value gives def.
// SECURITY: a value out of range is an error, never silently clamped (fail closed, CWE-20).
func envInt(name string, def, lo, hi int64) (int64, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", name, lo, hi)
	}
	return n, nil
}

// socketPath returns the validated P2P_WEB_SOCKET.
func socketPath() (string, error) {
	sock := os.Getenv("P2P_WEB_SOCKET")
	if sock == "" {
		sock = "/run/p2p-web/web.sock"
	}
	if !strings.HasPrefix(sock, "/") || len(sock) > 100 {
		return "", errors.New("P2P_WEB_SOCKET must be an absolute path of at most 100 bytes")
	}
	return sock, nil
}

// healthcheck asks the running runner for its info record over the socket. The image has no
// shell, so the binary checks itself (used by the compose healthcheck).
func healthcheck(sock string) error {
	c := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		}}}
	res, err := c.Get("http://web/v1/web/info")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func main() { os.Exit(run()) }

func run() int {
	fs := flag.NewFlagSet("p2pweb", flag.ContinueOnError)
	check := fs.Bool("check", false, "validate the configuration and environment, print the info record, exit")
	health := fs.Bool("healthcheck", false, "ask the running runner for its info record and exit 0 or 1")
	ver := fs.Bool("version", false, "print the version and exit")
	nativeHost := fs.Bool("native-host", false, "run as the desktop host: egress proxy in-process, the runner as a confined child (ADR-057 NB7)")
	brokered := fs.Bool("brokered", false, "internal: the child of --native-host; connections arrive on stdin, proxy connections on stdout")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return 2
	}
	if *ver {
		fmt.Println("p2pweb " + webrunner.Version)
		return 0
	}
	log.SetFlags(log.LstdFlags | log.LUTC)
	die := func(code int, err error) int {
		fmt.Fprintln(os.Stderr, "p2pweb:", err)
		return code
	}
	if *nativeHost {
		return runNativeHost(*check)
	}
	if *brokered && (*check || *health) {
		return die(2, errors.New("--brokered cannot be combined with --check or --healthcheck"))
	}
	var sock string
	var err error
	if !*brokered {
		if sock, err = socketPath(); err != nil {
			return die(2, err)
		}
	}
	if *health {
		if err := healthcheck(sock); err != nil {
			return 1
		}
		return 0
	}
	// SECURITY: never as root (CWE-250, CIS Docker 4.1).
	if os.Geteuid() == 0 {
		return die(2, errors.New("refusing to run as root; run as a dedicated non-root UID"))
	}
	// SECURITY: the runner must have no way out of its own; the egress proxy is the only path
	// (NIST SC-7). Checked on the routing table, without sending a packet.
	network := "internal"
	if *brokered {
		// SECURITY: the host passes its channels as stdin and stdout; anything else is a mistake (fail closed).
		if !webbroker.IsSocket(os.Stdin) || !webbroker.IsSocket(os.Stdout) {
			return die(2, errors.New("--brokered needs the host's channels on stdin and stdout"))
		}
		// SECURITY: "internal" only when the process provably cannot open a socket (inside p2p-nativebox).
		// Otherwise the host chose "unsandboxed": the runner says so and nodes use it only when their
		// operator allowed that explicitly (web_allow_unconfined, NIST SC-7).
		if err := webbroker.SocketsBlocked(); err != nil {
			network = "unconfined"
			log.Printf("p2pweb: WARNING: %v; reporting network unconfined", err)
		}
	} else if err := webrunner.CheckNoDefaultRoute(); err != nil {
		switch os.Getenv("P2P_WEB_ALLOW_DIRECT") {
		case "1":
			// SECURITY-WARNING: INSECURE - DEV ONLY. The runner says so in its info record; nodes
			// do not forward fetches to a runner that reports "direct".
			network = "direct"
			log.Printf("p2pweb: WARNING: %v; continuing because P2P_WEB_ALLOW_DIRECT=1 (INSECURE, DEV ONLY)", err)
		case "", "0":
			return die(2, err)
		default:
			return die(2, errors.New("P2P_WEB_ALLOW_DIRECT must be 0 or 1"))
		}
	} else if v := os.Getenv("P2P_WEB_ALLOW_DIRECT"); v != "" && v != "0" && v != "1" {
		return die(2, errors.New("P2P_WEB_ALLOW_DIRECT must be 0 or 1"))
	}
	gid := os.Getenv("P2P_WEB_GATEWAY_ID")
	if !gatewayIDRe.MatchString(gid) {
		return die(2, errors.New("P2P_WEB_GATEWAY_ID is missing or invalid"))
	}
	raw, err := os.ReadFile(os.Getenv("P2P_WEB_GATEWAY_PUBKEY_FILE"))
	if err != nil {
		return die(2, errors.New("P2P_WEB_GATEWAY_PUBKEY_FILE is missing or unreadable"))
	}
	pub, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(pub) != 32 {
		return die(2, errors.New("P2P_WEB_GATEWAY_PUBKEY_FILE must hold 64 hex characters"))
	}
	proxy := strings.TrimSpace(os.Getenv("P2P_WEB_PROXY"))
	if *brokered {
		proxy = brokerProxyAddr
	} else if !proxyRe.MatchString(proxy) {
		return die(2, errors.New("P2P_WEB_PROXY must be host:port of the egress proxy, for example egress:3128"))
	}
	var lim webrunner.Limits
	if lim.MaxBodyBytes, err = envInt("P2P_WEB_MAX_BODY_BYTES", 2<<20, 64<<10, 8<<20); err != nil {
		return die(2, err)
	}
	text, err := envInt("P2P_WEB_MAX_TEXT_BYTES", 200<<10, 4<<10, 1<<20)
	if err != nil {
		return die(2, err)
	}
	lim.MaxTextBytes = int(text)
	secs, err := envInt("P2P_WEB_TIMEOUT_S", 20, 5, 60)
	if err != nil {
		return die(2, err)
	}
	lim.Timeout = time.Duration(secs) * time.Second
	conc, err := envInt("P2P_WEB_MAX_CONCURRENT", 4, 1, 16)
	if err != nil {
		return die(2, err)
	}
	var dial func(context.Context) (net.Conn, error)
	if *brokered {
		if dial, err = webbroker.Dialer(os.Stdout); err != nil {
			return die(2, err)
		}
	}
	fetcher, err := webrunner.NewFetcherDial(proxy, lim, dial)
	if err != nil {
		return die(2, fmt.Errorf("P2P_WEB_PROXY: %w", err))
	}
	srv := webrunner.NewServer(fetcher, node.NewEnvelopeVerifier(gid, pub), network, int(conc))
	switch os.Getenv("P2P_WEB_BROWSER") {
	case "", "0":
	case "1":
		if *brokered {
			// The browser needs sockets of its own (Chromium, Node); it is not offered on native nodes yet.
			return die(2, errors.New("P2P_WEB_BROWSER=1 is not supported on the built-in (native) web runner"))
		}
		bsecs, err := envInt("P2P_WEB_BROWSER_TIMEOUT_S", 60, 20, 120)
		if err != nil {
			return die(2, err)
		}
		bconc, err := envInt("P2P_WEB_BROWSER_MAX_CONCURRENT", 1, 1, 4)
		if err != nil {
			return die(2, err)
		}
		b, err := webrunner.NewBrowser(browserNode, browserMCP, browserChromium, proxy,
			webrunner.BrowseLimits{MaxTextBytes: lim.MaxTextBytes, Timeout: time.Duration(bsecs) * time.Second})
		if err != nil {
			// SECURITY: fail closed: a runner asked for a browser it does not have does not start.
			return die(2, fmt.Errorf("P2P_WEB_BROWSER=1 needs the browser image: %w", err))
		}
		srv.SetBrowser(b, int(bconc))
	default:
		return die(2, errors.New("P2P_WEB_BROWSER must be 0 or 1"))
	}
	if *check {
		out, _ := json.MarshalIndent(srv.Info(), "", "  ")
		fmt.Println(string(out))
		return 0
	}
	var ln net.Listener
	if *brokered {
		if ln, err = webbroker.Listener(os.Stdin); err != nil {
			return die(2, err)
		}
		sock = "broker"
	} else {
		// A socket left by an earlier run is removed; anything else at that path is refused.
		if fi, err := os.Lstat(sock); err == nil {
			if fi.Mode()&os.ModeSocket == 0 {
				return die(2, errors.New("P2P_WEB_SOCKET exists and is not a socket"))
			}
			_ = os.Remove(sock)
		}
		old := syscall.Umask(0o117) // socket created 0660: the node's group may connect, others not
		ln, err = net.Listen("unix", sock)
		syscall.Umask(old)
		if err != nil {
			return die(1, fmt.Errorf("listen: %w", err))
		}
	}
	hs := &http.Server{Handler: srv,
		// SECURITY: bounded request headers and slow-client timeouts (CWE-400).
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(ctx)
	}()
	log.Printf("p2pweb %s: serving on %s, proxy %s, network %s, tools %s", webrunner.Version, sock, proxy, network,
		strings.Join(srv.Info()["tools"].([]string), ","))
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("p2pweb: %v", err)
		return 1
	}
	return 0
}
