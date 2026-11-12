package egress

// bridge_test.go: the socket bridge (bridge.go) end to end, with the fake resolver of proxy_test.go and a fake
// network, so the tests prove that a refused connection opened no connection to anything, that an allowed one went
// to the judged private address only, and that the limits hold (CWE-918, CWE-367, CWE-400). The client side uses a
// loopback TCP listener in place of the Unix socket, so the tests run on every platform; Serve takes any listener.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBridgeAddrOK(t *testing.T) {
	cases := map[string]bool{
		"10.0.0.5": true, "172.18.0.2": true, "192.168.1.10": true, "100.64.1.1": true, "fd00::5": true,
		"::ffff:172.18.0.2": true,
		// SECURITY: never public, loopback, link-local (metadata), multicast, unspecified or a known metadata address.
		"8.8.8.8": false, "1.1.1.1": false, "2606:4700::1111": false, "127.0.0.1": false, "::1": false,
		"169.254.169.254": false, "fe80::1": false, "224.0.0.1": false, "0.0.0.0": false, "::": false,
		"100.100.100.200": false, "168.63.129.16": false, "255.255.255.255": false,
	}
	for s, want := range cases {
		if got := BridgeAddrOK(netip.MustParseAddr(s)); got != want {
			t.Errorf("BridgeAddrOK(%s) = %v, want %v", s, got, want)
		}
	}
	if BridgeAddrOK(netip.Addr{}) {
		t.Error("the zero address passed")
	}
}

func TestParseBridgeTarget(t *testing.T) {
	good := map[string]string{
		"windows:7400": "windows:7400", " WINDOWS:7400 ": "windows:7400", "172.18.0.2:7400": "172.18.0.2:7400",
		"[fd00::5]:7400": "[fd00::5]:7400",
	}
	for in, want := range good {
		tg, err := ParseBridgeTarget(in)
		if err != nil || tg.String() != want {
			t.Errorf("ParseBridgeTarget(%q) = %v, %v; want %s", in, tg, err, want)
		}
	}
	for _, in := range []string{"", "windows", "windows:", "windows:0", "windows:65536", "windows:http", "8.8.8.8:7400",
		"127.0.0.1:7400", "169.254.169.254:80", "127.1:7400", "2130706433:7400", "a b:7400", "win/dows:7400",
		"[fe80::1%eth0]:7400", "windows:7400,other:7400"} {
		if _, err := ParseBridgeTarget(in); err == nil {
			t.Errorf("ParseBridgeTarget(%q) was accepted", in)
		}
	}
}

func TestNewBridgeRefusesBadTargets(t *testing.T) {
	if _, err := NewBridge(BridgeConfig{}); err == nil {
		t.Error("an empty target was accepted")
	}
	pub := RelayTarget{Host: "8.8.8.8", Port: 7400, ip: netip.MustParseAddr("8.8.8.8")}
	if _, err := NewBridge(BridgeConfig{Target: pub}); err == nil {
		t.Error("a public IP target was accepted")
	}
	if _, err := NewBridge(BridgeConfig{Target: RelayTarget{Host: "windows", Port: 7400}, MaxConns: -1}); err == nil {
		t.Error("a negative limit was accepted")
	}
}

// TestBridgeDefaultDialerRefuses checks the Control hook of the default dialer without any network: a public or
// loopback address and a port other than the target's are refused before connect(2).
func TestBridgeDefaultDialerRefuses(t *testing.T) {
	b, err := NewBridge(BridgeConfig{Target: RelayTarget{Host: "windows", Port: 7400}})
	if err != nil {
		t.Fatal(err)
	}
	for addr, code := range map[string]string{"8.8.8.8:7400": CodeAddress, "127.0.0.1:7400": CodeAddress,
		"169.254.169.254:7400": CodeAddress, "172.18.0.2:80": CodePort} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, err := b.cfg.Dial(ctx, "tcp", addr)
		cancel()
		var ref *Refusal
		if !errors.As(err, &ref) || ref.Code != code {
			t.Errorf("dial %s: %v, want refusal %s", addr, err, code)
		}
	}
}

// bridgeNet maps "address:port" to a local server and records every dial; it applies the bridge's address rule
// as the real Control hook would.
type bridgeNet struct {
	mu     sync.Mutex
	routes map[string]string
	dials  []string
}

func (f *bridgeNet) dial(ctx context.Context, network, address string) (net.Conn, error) {
	f.mu.Lock()
	f.dials = append(f.dials, address)
	to, ok := f.routes[address]
	f.mu.Unlock()
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !BridgeAddrOK(ap.Addr()) {
		return nil, refuse(CodeAddress, 403)
	}
	if !ok {
		return nil, errors.New("connection refused")
	}
	var d net.Dialer
	return d.DialContext(ctx, network, to)
}

func (f *bridgeNet) dialed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.dials...)
}

type bridgeLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *bridgeLog) logf(format string, args ...any) {
	l.mu.Lock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
	l.mu.Unlock()
}

// wait returns the log once it has n lines, or fails after a few seconds.
func (l *bridgeLog) wait(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		l.mu.Lock()
		if len(l.lines) >= n {
			out := append([]string(nil), l.lines...)
			l.mu.Unlock()
			return out
		}
		l.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected %d log lines, have %v", n, l.lines)
	return nil
}

// upperServer answers every line with the same line in upper case; with silent set it reads and never answers.
func upperServer(t *testing.T, silent bool) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if !silent {
						_, _ = io.WriteString(c, strings.ToUpper(line))
					}
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

type bridgeEnv struct {
	dns  *fakeDNS
	net  *bridgeNet
	log  *bridgeLog
	addr string // where a client connects (stands in for the Unix socket)
}

func newBridgeEnv(t *testing.T, cfg BridgeConfig, answers []string, server string) *bridgeEnv {
	t.Helper()
	e := &bridgeEnv{
		dns: &fakeDNS{answers: map[string][][]string{"windows": {answers}}},
		net: &bridgeNet{routes: map[string]string{"172.18.0.2:7400": server}},
		log: &bridgeLog{},
	}
	cfg.Target = RelayTarget{Host: "windows", Port: 7400}
	cfg.Resolver, cfg.Dial, cfg.Logf = e.dns, e.net.dial, e.log.logf
	b, err := NewBridge(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- b.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	e.addr = ln.Addr().String()
	return e
}

func (e *bridgeEnv) connect(t *testing.T) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", e.addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	return c
}

// closedWithoutBytes reports whether the bridge closed c without sending anything.
func closedWithoutBytes(c net.Conn) bool {
	n, err := c.Read(make([]byte, 1))
	return n == 0 && err != nil
}

func TestBridgeCarriesBytesToTheJudgedAddress(t *testing.T) {
	e := newBridgeEnv(t, BridgeConfig{}, []string{"172.18.0.2"}, upperServer(t, false))
	c := e.connect(t)
	if _, err := io.WriteString(c, "run job one\n"); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil || line != "RUN JOB ONE\n" {
		t.Fatalf("answer %q, %v", line, err)
	}
	_ = c.Close()
	lines := e.log.wait(t, 1)
	if !strings.Contains(lines[0], "kind=bridge target=windows:7400 outcome=ok bytes_up=12 bytes_down=12") {
		t.Errorf("log line %q", lines[0])
	}
	if d := e.net.dialed(); len(d) != 1 || d[0] != "172.18.0.2:7400" {
		t.Errorf("dials %v, want only the judged address", d)
	}
	for _, l := range lines {
		if strings.Contains(l, "run job") || strings.Contains(l, "RUN JOB") {
			t.Errorf("traffic in the log: %q", l) // SECURITY: no byte of the traffic is logged (CWE-532)
		}
	}
}

func TestBridgeRefusesPublicAndMixedAnswers(t *testing.T) {
	for name, answers := range map[string][]string{
		"public":    {"8.8.8.8"},
		"mixed":     {"172.18.0.2", "8.8.8.8"},
		"loopback":  {"127.0.0.1"},
		"metadata":  {"169.254.169.254"},
		"rebinding": {"172.18.0.2", "::1"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newBridgeEnv(t, BridgeConfig{}, answers, upperServer(t, false))
			c := e.connect(t)
			_, _ = io.WriteString(c, "x\n")
			if !closedWithoutBytes(c) {
				t.Error("the connection was carried")
			}
			if l := e.log.wait(t, 1); !strings.Contains(l[0], "outcome=refused:"+CodeAddress) {
				t.Errorf("log %q", l[0])
			}
			if d := e.net.dialed(); len(d) != 0 {
				t.Errorf("dials %v, want none", d) // SECURITY: refused before any connection (CWE-918)
			}
		})
	}
}

func TestBridgeResolveFailure(t *testing.T) {
	e := newBridgeEnv(t, BridgeConfig{}, nil, upperServer(t, false))
	c := e.connect(t)
	if !closedWithoutBytes(c) {
		t.Error("carried without an address")
	}
	if l := e.log.wait(t, 1); !strings.Contains(l[0], "outcome=refused:"+CodeResolve) {
		t.Errorf("log %q", l[0])
	}
}

func TestBridgeLimits(t *testing.T) {
	t.Run("busy", func(t *testing.T) {
		e := newBridgeEnv(t, BridgeConfig{MaxConns: 1}, []string{"172.18.0.2"}, upperServer(t, false))
		first := e.connect(t)
		_, _ = io.WriteString(first, "hold\n")
		if _, err := bufio.NewReader(first).ReadString('\n'); err != nil {
			t.Fatal(err)
		}
		second := e.connect(t)
		if !closedWithoutBytes(second) {
			t.Error("a second connection was carried with MaxConns 1")
		}
		if l := e.log.wait(t, 1); !strings.Contains(l[0], "outcome=refused:"+CodeBusy) {
			t.Errorf("log %q", l[0])
		}
	})
	t.Run("rate", func(t *testing.T) {
		e := newBridgeEnv(t, BridgeConfig{RatePerMinute: 1}, []string{"172.18.0.2"}, upperServer(t, false))
		first := e.connect(t)
		_ = first.Close()
		e.log.wait(t, 1)
		second := e.connect(t)
		if !closedWithoutBytes(second) {
			t.Error("a second connection in the same minute was carried with RatePerMinute 1")
		}
		if l := e.log.wait(t, 2); !strings.Contains(l[1], "outcome=refused:"+CodeRate) {
			t.Errorf("log %q", l[1])
		}
	})
	t.Run("idle", func(t *testing.T) {
		e := newBridgeEnv(t, BridgeConfig{IdleTimeout: 300 * time.Millisecond}, []string{"172.18.0.2"}, upperServer(t, true))
		c := e.connect(t)
		_, _ = io.WriteString(c, "never answered\n")
		start := time.Now()
		if !closedWithoutBytes(c) {
			t.Error("a silent connection got bytes")
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("a silent connection stayed open %v", d) // SECURITY: no connection is held for ever (CWE-400)
		}
	})
}
