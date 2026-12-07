//go:build linux

package webbroker

// child.go -- the web runner's side of the broker (p2pweb --brokered). The runner gets every connection it
// uses from the host: node connections through Listener, proxy connections through Dialer. It cannot make
// one itself when it runs inside p2p-nativebox (seccomp bans socket, connect, bind, listen and accept);
// SocketsBlocked proves that at start-up so the runner reports network "internal" only when it is true.

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"
	"syscall"
	"time"
)

// ErrRefused is returned by Dialer when the host gave no connection (its limit, or it is stopping).
var ErrRefused = errors.New("webbroker: the host refused a proxy connection")

// Listener returns the node connections the host passes on f (the child's stdin).
func Listener(f *os.File) (net.Listener, error) {
	uc, err := unixConn(f)
	if err != nil {
		return nil, err
	}
	return &childListener{ch: uc}, nil
}

type childListener struct {
	ch   *net.UnixConn
	mu   sync.Mutex
	shut bool
}

// Accept waits for the next passed connection. SECURITY: a message with another tag or no descriptor
// stops the listener (fail closed, CWE-20).
func (l *childListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.shut {
		return nil, net.ErrClosed
	}
	tag, f, err := recvFD(l.ch)
	if err != nil {
		return nil, net.ErrClosed
	}
	if tag != tagAccept || f == nil {
		if f != nil {
			f.Close()
		}
		return nil, errors.New("webbroker: unexpected message from the host")
	}
	return fileConn(f)
}

func (l *childListener) Close() error {
	l.shut = true
	return l.ch.Close()
}

func (l *childListener) Addr() net.Addr { return &net.UnixAddr{Name: "broker", Net: "unix"} }

// Dialer returns a dial function that asks the host on f (the child's stdout) for one proxy connection.
// Requests are serialized (one outstanding at a time), each bounded by ctx and a 10 s deadline.
func Dialer(f *os.File) (func(ctx context.Context) (net.Conn, error), error) {
	uc, err := unixConn(f)
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	return func(ctx context.Context) (net.Conn, error) {
		mu.Lock()
		defer mu.Unlock()
		deadline := time.Now().Add(10 * time.Second)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		_ = uc.SetDeadline(deadline)
		defer uc.SetDeadline(time.Time{})
		if err := sendFD(uc, tagDial, nil); err != nil {
			return nil, err
		}
		tag, pf, err := recvFD(uc)
		if err != nil {
			return nil, err
		}
		switch {
		case tag == tagConn && pf != nil:
			return fileConn(pf)
		case tag == tagRefuse && pf == nil:
			return nil, ErrRefused
		}
		if pf != nil {
			pf.Close()
		}
		return nil, errors.New("webbroker: unexpected answer from the host")
	}, nil
}

// SocketsBlocked returns nil when this process cannot create a TCP, UDP or Unix socket, which is what
// p2p-nativebox's seccomp filter guarantees. Otherwise it says the process is not confined.
//
// SECURITY: the runner claims network "internal" only after this check (NIST SC-7, fail closed).
func SocketsBlocked() error {
	for _, family := range []int{syscall.AF_INET, syscall.AF_INET6, syscall.AF_UNIX, syscall.AF_NETLINK} {
		for _, typ := range []int{syscall.SOCK_STREAM, syscall.SOCK_DGRAM} {
			fd, err := syscall.Socket(family, typ|syscall.SOCK_CLOEXEC, 0)
			if err == nil {
				syscall.Close(fd)
				return errors.New("this process can open sockets: it is not running inside p2p-nativebox")
			}
			if !errors.Is(err, syscall.EPERM) && !errors.Is(err, syscall.EACCES) && !errors.Is(err, syscall.ENOSYS) &&
				!errors.Is(err, syscall.EAFNOSUPPORT) {
				return errors.New("socket creation failed for another reason than the sandbox: " + err.Error())
			}
		}
	}
	return nil
}

// IsSocket reports whether f is a socket (the channels the host passes as stdin and stdout).
func IsSocket(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeSocket != 0
}
