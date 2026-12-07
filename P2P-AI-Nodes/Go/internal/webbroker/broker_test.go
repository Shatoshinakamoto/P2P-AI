//go:build linux

// Tests for the web runner broker (ADR-057 NB7): a node request reaches the child only through the
// host's accept channel, the child's only way out is a proxy connection the host serves, and malformed
// channel messages are refused. The child here is this test binary re-executed (TestMain), not
// sandboxed: confinement itself is proven by p2p-nativebox's probe and by the e2e run.
package webbroker

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const childEnv = "WEBBROKER_TEST_CHILD"

// TestMain turns the binary into the fake web runner when childEnv is set: it serves HTTP on the
// passed connections and, for each request, fetches "/up" through one proxy connection.
func TestMain(m *testing.M) {
	if os.Getenv(childEnv) == "1" {
		os.Exit(fakeChild())
	}
	os.Exit(m.Run())
}

func fakeChild() int {
	ln, err := Listener(os.Stdin)
	if err != nil {
		return 3
	}
	dial, err := Dialer(os.Stdout)
	if err != nil {
		return 3
	}
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
	}}
	_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := client.Get("http://proxy.invalid/up")
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		fmt.Fprintf(w, "child got: %s", b)
	}))
	return 0
}

func TestHostRoundTrip(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "web.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var seenRemote string
	proxy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenRemote = r.RemoteAddr
		io.WriteString(w, "from proxy "+r.URL.Path)
	})
	self, _ := os.Executable()
	h := &Host{Proxy: proxy, Command: func() *exec.Cmd {
		c := exec.Command(self)
		c.Env = []string{childEnv + "=1"}
		return c
	}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.Run(ctx, Accept(ln)) }()
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		}}}
	for i := 0; i < 3; i++ {
		res, err := client.Get("http://web/x")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(b) != "child got: from proxy /up" {
			t.Fatalf("answer %q", b)
		}
	}
	if !strings.HasPrefix(seenRemote, "127.0.0.1:") {
		t.Fatalf("proxy saw remote %q, want loopback", seenRemote)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestRecvRefusesTwoDescriptors(t *testing.T) {
	a, b, err := seqpacketPair()
	if err != nil {
		t.Fatal(err)
	}
	ua, _ := unixConn(a)
	ub, _ := unixConn(b)
	defer ua.Close()
	defer ub.Close()
	f1, _ := os.Open(os.DevNull)
	f2, _ := os.Open(os.DevNull)
	defer f1.Close()
	defer f2.Close()
	if _, _, err := ua.WriteMsgUnix([]byte{tagAccept}, syscall.UnixRights(int(f1.Fd()), int(f2.Fd())), nil); err != nil {
		t.Fatal(err)
	}
	if _, f, err := recvFD(ub); err == nil || f != nil {
		t.Fatal("a message with two descriptors was accepted")
	}
}

func TestChildDialRefusedAndBadAnswer(t *testing.T) {
	a, b, _ := seqpacketPair()
	host, _ := unixConn(a)
	defer host.Close()
	dial, err := Dialer(b)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		recvFD(host)
		sendFD(host, tagRefuse, nil)
		recvFD(host)
		sendFD(host, tagConn, nil) // a "connection" without a descriptor
	}()
	if _, err := dial(context.Background()); err != ErrRefused {
		t.Fatalf("err = %v, want ErrRefused", err)
	}
	if c, err := dial(context.Background()); err == nil || c != nil {
		t.Fatal("an answer without a descriptor was accepted")
	}
}

func TestHostStopsServingAChildThatSendsDescriptors(t *testing.T) {
	a, b, _ := seqpacketPair()
	hostSide, _ := unixConn(a)
	child, _ := unixConn(b)
	defer child.Close()
	stopped := make(chan struct{})
	h := &Host{}
	go func() { h.serveDials(hostSide, newChanListener(), make(chan struct{})); close(stopped) }()
	f, _ := os.Open(os.DevNull)
	defer f.Close()
	sendFD(child, tagDial, f)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("host kept serving a child that sent a descriptor")
	}
}

func TestSocketsBlockedOutsideSandbox(t *testing.T) {
	if SocketsBlocked() == nil {
		t.Fatal("SocketsBlocked said yes in an unconfined test process")
	}
}
