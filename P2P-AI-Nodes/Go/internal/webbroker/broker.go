//go:build linux

// Package webbroker runs the web runner (p2pweb) on a computer without containers (ADR-057 NB7,
// docs/features/native-web-tools.md).
//
// In the container stack the web runner sits on an internal Docker network whose only neighbour with a
// way out is the egress proxy. A desktop has no such network, so this package recreates the same rule
// with file-descriptor passing instead of networking:
//
//   - The host side (Host, outside any sandbox) listens on the node-facing Unix socket, runs the egress
//     proxy in-process, and starts the web runner as a child. The child normally runs inside
//     p2p-nativebox, whose seccomp filter forbids creating, connecting, binding or accepting sockets.
//   - The child gets two SOCK_SEQPACKET channels as stdin and stdout. On stdin the host hands it every
//     accepted node connection (SCM_RIGHTS). On stdout the child asks for an upstream connection ("D")
//     and the host answers with one end of a fresh socketpair whose other end the egress proxy serves.
//   - So the only connections the child can ever hold are the ones the host gave it: node requests in,
//     egress proxy out. It cannot reach the LAN, the host, Ollama or the gateway (NIST SC-7, CWE-918).
//
// Inputs and trust boundaries: node connections (the node is trusted to forward gateway-signed
// envelopes, which the child verifies itself); the child's channel messages (untrusted: a compromised
// child may send anything; the host only ever answers "D" with a proxy connection and drops the channel
// on any other message, CWE-20); the egress proxy enforces public-only destinations as everywhere else.
//
// Dependencies: Go standard library (syscall for socketpair and SCM_RIGHTS), internal/egress.
package webbroker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// Message tags on the channels. One byte each, so a message is never ambiguous.
const (
	tagAccept = 'A' // host -> child on stdin: an accepted node connection
	tagDial   = 'D' // child -> host on stdout: please give me a proxy connection
	tagConn   = 'C' // host -> child on stdout: here is the proxy connection
	tagRefuse = 'E' // host -> child on stdout: no connection (limit reached or shutting down)
)

// maxPendingDials bounds the proxy connections one child may hold open at once (CWE-400).
const maxPendingDials = 32

// seqpacketPair returns a connected SOCK_SEQPACKET pair (message boundaries kept, close-on-exec).
func seqpacketPair() (a, b *os.File, err error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	return os.NewFile(uintptr(fds[0]), "broker-a"), os.NewFile(uintptr(fds[1]), "broker-b"), nil
}

// streamPair returns a connected SOCK_STREAM pair (close-on-exec).
func streamPair() (a, b *os.File, err error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	return os.NewFile(uintptr(fds[0]), "stream-a"), os.NewFile(uintptr(fds[1]), "stream-b"), nil
}

// sendFD sends one tag byte and, when f is not nil, the descriptor f with it.
func sendFD(ch *net.UnixConn, tag byte, f *os.File) error {
	var oob []byte
	if f != nil {
		oob = syscall.UnixRights(int(f.Fd()))
	}
	_, _, err := ch.WriteMsgUnix([]byte{tag}, oob, nil)
	return err
}

// recvFD reads one message: its tag and the descriptor it carried, if any.
//
// SECURITY: a message with more than one descriptor, or a descriptor on a tag that carries none, closes
// every received descriptor and fails (CWE-20, no descriptor leak CWE-403).
func recvFD(ch *net.UnixConn) (byte, *os.File, error) {
	buf := make([]byte, 1)
	oob := make([]byte, syscall.CmsgSpace(4*4))
	n, oobn, flags, _, err := ch.ReadMsgUnix(buf, oob)
	if err != nil {
		return 0, nil, err
	}
	if n != 1 {
		return 0, nil, errors.New("webbroker: empty message")
	}
	var fds []int
	if oobn > 0 {
		msgs, err := syscall.ParseSocketControlMessage(oob[:oobn])
		if err != nil {
			return 0, nil, err
		}
		for _, m := range msgs {
			got, err := syscall.ParseUnixRights(&m)
			if err == nil {
				fds = append(fds, got...)
			}
		}
	}
	closeAll := func() {
		for _, fd := range fds {
			_ = syscall.Close(fd)
		}
	}
	if flags&syscall.MSG_CTRUNC != 0 || len(fds) > 1 {
		closeAll()
		return 0, nil, errors.New("webbroker: too many descriptors in one message")
	}
	if len(fds) == 0 {
		return buf[0], nil, nil
	}
	syscall.CloseOnExec(fds[0])
	return buf[0], os.NewFile(uintptr(fds[0]), "passed"), nil
}

// fileConn turns a passed descriptor into a net.Conn and closes the descriptor's *os.File copy.
func fileConn(f *os.File) (net.Conn, error) {
	defer f.Close()
	return net.FileConn(f)
}

// unixConn wraps an *os.File holding a socket as *net.UnixConn (for ReadMsgUnix/WriteMsgUnix).
func unixConn(f *os.File) (*net.UnixConn, error) {
	c, err := net.FileConn(f)
	if err != nil {
		return nil, err
	}
	f.Close()
	uc, ok := c.(*net.UnixConn)
	if !ok {
		c.Close()
		return nil, errors.New("webbroker: not a Unix socket")
	}
	return uc, nil
}

// localConn reports a loopback remote address, so the egress proxy's client check (which admits only
// loopback and private peers) accepts connections the host created itself.
type localConn struct{ net.Conn }

func (localConn) RemoteAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1} }

// chanListener is a net.Listener fed by the host with connections it created.
type chanListener struct {
	ch   chan net.Conn
	done chan struct{}
	once sync.Once
}

func newChanListener() *chanListener {
	return &chanListener{ch: make(chan net.Conn), done: make(chan struct{})}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error { l.once.Do(func() { close(l.done) }); return nil }

func (l *chanListener) Addr() net.Addr { return &net.UnixAddr{Name: "egress", Net: "unix"} }

func (l *chanListener) push(c net.Conn) bool {
	select {
	case l.ch <- c:
		return true
	case <-l.done:
		return false
	}
}

// Host is the side outside the sandbox.
type Host struct {
	// Proxy is the egress proxy (internal/egress.Proxy) that serves every upstream connection.
	Proxy http.Handler
	// Command builds the child command (p2p-nativebox exec ... -- p2pweb --brokered, or p2pweb
	// --brokered alone for the unsandboxed choice). Stdin, Stdout and ExtraFiles are set by Run.
	Command func() *exec.Cmd
	// Logf logs host events (never request content).
	Logf func(format string, args ...any)
}

// Run serves node connections from conns (see Accept) through one child until ctx ends or the child exits. It returns
// the child's exit error (nil on a clean stop by ctx). The caller restarts it with a pause.
//
// SECURITY: the child's end of each channel is the only descriptor it inherits besides stderr; every
// host-side descriptor is close-on-exec (CWE-403). A child that sends anything but "D" loses its dial
// channel (CWE-20). At most maxPendingDials proxy connections are open per child (CWE-400).
func (h *Host) Run(ctx context.Context, conns <-chan net.Conn) error {
	acceptHost, acceptChild, err := seqpacketPair()
	if err != nil {
		return err
	}
	dialHost, dialChild, err := seqpacketPair()
	if err != nil {
		acceptHost.Close()
		acceptChild.Close()
		return err
	}
	cmd := h.Command()
	cmd.Stdin, cmd.Stdout = acceptChild, dialChild
	if cmd.Stderr == nil {
		cmd.Stderr = os.Stderr
	}
	startErr := cmd.Start()
	// The child has its own copies now (or failed to start); the host keeps only its ends.
	acceptChild.Close()
	dialChild.Close()
	if startErr != nil {
		acceptHost.Close()
		dialHost.Close()
		return fmt.Errorf("webbroker: start the web runner: %w", startErr)
	}
	acc, err := unixConn(acceptHost)
	if err != nil {
		dialHost.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	dial, err := unixConn(dialHost)
	if err != nil {
		acc.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	proxyLn := newChanListener()
	srv := &http.Server{Handler: h.Proxy,
		// SECURITY: bounded headers and slow-client timeouts, as p2pegress (CWE-400).
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	go func() { _ = srv.Serve(proxyLn) }()

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); h.serveDials(dial, proxyLn, stop) }()
	go func() { defer wg.Done(); h.forwardAccepts(conns, acc, stop) }()

	var res error
	select {
	case res = <-exited:
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-exited
	}
	close(stop)
	acc.Close()
	dial.Close()
	proxyLn.Close()
	sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = srv.Shutdown(sctx)
	cancel()
	wg.Wait()
	return res
}

// forwardAccepts hands each node connection to the child until stop closes or the channel breaks.
// Connections come from one accept loop that outlives the child (Accept), so none is lost on a restart.
func (h *Host) forwardAccepts(conns <-chan net.Conn, acc *net.UnixConn, stop chan struct{}) {
	for {
		var c net.Conn
		select {
		case c = <-conns:
		case <-stop:
			return
		}
		uc, ok := c.(*net.UnixConn)
		if !ok {
			c.Close()
			continue
		}
		f, err := uc.File()
		uc.Close()
		if err != nil {
			continue
		}
		err = sendFD(acc, tagAccept, f)
		f.Close()
		if err != nil {
			return
		}
	}
}

// Accept runs ln's accept loop for the host's whole life, delivering connections on the returned channel.
// It stops when ln is closed.
func Accept(ln net.Listener) <-chan net.Conn {
	out := make(chan net.Conn)
	go func() {
		defer close(out)
		for {
			c, err := ln.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				time.Sleep(50 * time.Millisecond)
				continue
			}
			out <- c
		}
	}()
	return out
}

// serveDials answers the child's "D" requests with fresh proxy connections.
func (h *Host) serveDials(dial *net.UnixConn, proxyLn *chanListener, stop chan struct{}) {
	sem := make(chan struct{}, maxPendingDials)
	for {
		tag, f, err := recvFD(dial)
		if f != nil {
			// SECURITY: the child never sends descriptors; drop any and stop serving it (CWE-20).
			f.Close()
			h.logf("webbroker: the web runner sent a descriptor; closing its dial channel")
			return
		}
		if err != nil {
			return
		}
		if tag != tagDial {
			h.logf("webbroker: unexpected message from the web runner; closing its dial channel")
			return
		}
		select {
		case sem <- struct{}{}:
		default:
			if sendFD(dial, tagRefuse, nil) != nil {
				return
			}
			continue
		}
		hostEnd, childEnd, err := streamPair()
		if err != nil {
			<-sem
			if sendFD(dial, tagRefuse, nil) != nil {
				return
			}
			continue
		}
		c, err := fileConn(hostEnd)
		if err != nil {
			childEnd.Close()
			<-sem
			if sendFD(dial, tagRefuse, nil) != nil {
				return
			}
			continue
		}
		pc := &releaseConn{Conn: localConn{c}, release: func() { <-sem }}
		if !proxyLn.push(pc) {
			pc.Close()
			childEnd.Close()
			return
		}
		err = sendFD(dial, tagConn, childEnd)
		childEnd.Close()
		if err != nil {
			return
		}
		select {
		case <-stop:
			return
		default:
		}
	}
}

func (h *Host) logf(format string, args ...any) {
	if h.Logf != nil {
		h.Logf(format, args...)
	}
}

// releaseConn frees its slot once, when closed.
type releaseConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *releaseConn) Close() error {
	c.once.Do(c.release)
	return c.Conn.Close()
}
