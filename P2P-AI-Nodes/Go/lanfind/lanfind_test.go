// lanfind_test.go: LAN discovery answer/question round trip on loopback, the rate limit, and hostile answers.
// Security tests: mismatched instance names, malformed ids and ports are dropped (CWE-20); the responder answers only
// the one service question.
package lanfind

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const testID = "0123456789abcdef0123456789abcdef01234567"

func startResponder(t *testing.T, info Info) (*net.UDPAddr, context.CancelFunc) {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = Serve(ctx, pc, info, t.Logf); close(done) }()
	t.Cleanup(func() { cancel(); <-done; pc.Close() })
	return pc.LocalAddr().(*net.UDPAddr), cancel
}

func TestQueryFindsTheGateway(t *testing.T) {
	addr, _ := startResponder(t, Info{GatewayID: testID, Port: 8090})
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	got, err := Query(context.Background(), pc, addr, 500*time.Millisecond, 8)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	if got[0].GatewayID != testID || got[0].Port != 8090 || !got[0].IP.IsLoopback() || got[0].BaseURL() != "https://127.0.0.1:8090" {
		t.Fatalf("bad hint %+v", got[0])
	}
}

func TestServeRefusesBadInfo(t *testing.T) {
	pc, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer pc.Close()
	for _, in := range []Info{{GatewayID: "ABC", Port: 1}, {GatewayID: testID, Port: 0}, {GatewayID: testID, Port: 70000}} {
		if Serve(context.Background(), pc, in, nil) == nil {
			t.Fatalf("accepted %+v", in)
		}
	}
}

func TestOnlyTheServiceQuestionIsAnswered(t *testing.T) {
	q := func(name string, typ dnsmessage.Type, resp bool) []byte {
		b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: 7, Response: resp})
		_ = b.StartQuestions()
		_ = b.Question(dnsmessage.Question{Name: dnsmessage.MustNewName(name), Type: typ, Class: dnsmessage.ClassINET})
		m, _ := b.Finish()
		return m
	}
	if _, ok := question(q(Service, dnsmessage.TypePTR, false)); !ok {
		t.Fatal("service PTR not answered")
	}
	if _, ok := question(q(strings.ToUpper(Service), dnsmessage.TypePTR, false)); !ok {
		t.Fatal("names are case-insensitive")
	}
	for _, m := range [][]byte{q("_ssh._tcp.local.", dnsmessage.TypePTR, false), q(Service, dnsmessage.TypeA, false),
		q(Service, dnsmessage.TypePTR, true), []byte("junk"), nil} {
		if _, ok := question(m); ok {
			t.Fatalf("answered %q", m)
		}
	}
}

func TestHostileAnswersAreDropped(t *testing.T) {
	good, _ := answer(1, Info{GatewayID: testID, Port: 8090})
	if id, port, ok := parseAnswer(good); !ok || id != testID || port != 8090 {
		t.Fatal("own answer not parsed")
	}
	build := func(srvInst, txtInst, id string, port uint16) []byte {
		b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true})
		_ = b.StartAnswers()
		rh := func(n string) dnsmessage.ResourceHeader {
			return dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(n), Class: dnsmessage.ClassINET}
		}
		_ = b.SRVResource(rh(srvInst), dnsmessage.SRVResource{Port: port, Target: dnsmessage.MustNewName("x.local.")})
		_ = b.TXTResource(rh(txtInst), dnsmessage.TXTResource{TXT: []string{"id=" + id}})
		m, _ := b.Finish()
		return m
	}
	inst := instanceName(testID)
	other := instanceName(strings.Repeat("f", 40))
	for name, m := range map[string][]byte{
		"instance mismatch": build(inst, other, testID, 8090),
		"not the id's name": build(other, other, testID, 8090),
		"bad id":            build(inst, inst, strings.ToUpper(testID), 8090),
		"port 0":            build(inst, inst, testID, 0),
		"junk":              []byte{1, 2, 3},
	} {
		if _, _, ok := parseAnswer(m); ok {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestLocalSource(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.9", "172.20.0.1", "169.254.10.1", "fe80::1", "fd00::1", "::1"} {
		if !LocalSource(net.ParseIP(s)) {
			t.Fatalf("%s should be local", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "169.254.169.254", "0.0.0.0", "224.0.0.251", "2001:db8::1"} {
		if LocalSource(net.ParseIP(s)) {
			t.Fatalf("%s should not be local", s)
		}
	}
}

func TestAnswersAreRateLimited(t *testing.T) {
	addr, _ := startResponder(t, Info{GatewayID: testID, Port: 8090})
	pc, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer pc.Close()
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: 1})
	_ = b.StartQuestions()
	_ = b.Question(dnsmessage.Question{Name: dnsmessage.MustNewName(Service), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET})
	q, _ := b.Finish()
	for i := 0; i < 100; i++ {
		_, _ = pc.WriteTo(q, addr)
	}
	_ = pc.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
	n := 0
	buf := make([]byte, 1500)
	for {
		if _, _, err := pc.ReadFrom(buf); err != nil {
			break
		}
		n++
	}
	if n == 0 || n > answersPerSecond+10 {
		t.Fatalf("%d answers to 100 questions; want 1-%d", n, answersPerSecond+10)
	}
}
