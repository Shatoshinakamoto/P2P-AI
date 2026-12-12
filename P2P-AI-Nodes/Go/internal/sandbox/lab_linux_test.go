//go:build linux

package sandbox

import (
	"net"
	"strconv"
	"testing"
)

// TestRunCanariesDetectsListener checks the host-loopback canary: a listener on a configured port
// must fail the run, and the positive control must pass wherever loopback works.
func TestRunCanariesDetectsListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback")
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	r := RunCanaries([]int{port})
	if r.OK {
		t.Fatal("a listening host-loopback port passed the canaries")
	}
	var sawPort, sawControl bool
	for _, c := range r.Canary {
		if c.Name == "host-loopback:"+strconv.Itoa(port) {
			sawPort = !c.OK
		}
		if c.Name == "loopback-control" {
			sawControl = c.OK
		}
	}
	if !sawPort || !sawControl {
		t.Fatalf("canaries: %+v", r.Canary)
	}
}
