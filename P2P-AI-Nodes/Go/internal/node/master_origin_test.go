package node

// master_origin_test.go -- ADR-032 phase 2 / ADR-037: the node's serve_master switch. Default false (opt in since
// ADR-037); with false a
// command of origin "master" is refused with origin_denied before any handler, whatever the gateway sent (CWE-636);
// the setting is reported in the capabilities and parsed as a strict boolean.

import (
	"strings"
	"testing"
)

func TestServeMasterDefaultOffAndStrict(t *testing.T) {
	base := `{"node_name":"n","gateway_url":"https://gw.example.org","gateway_id":"g","gateway_public_key_hex":"` + strings.Repeat("ab", 32) + `"`
	c, err := ParseConfig([]byte(base + `}`))
	if err != nil || c.ServeMaster || c.ServePublicNetwork {
		t.Fatalf("defaults: serve_master and serve_public_network must be off: %v %+v", err, c)
	}
	if c, err = ParseConfig([]byte(base + `,"serve_master":true}`)); err != nil || !c.ServeMaster {
		t.Fatalf("opt-in not read: %v", err)
	}
	if _, err = ParseConfig([]byte(base + `,"serve_master":"no"}`)); err == nil {
		t.Fatal("a non-boolean serve_master was accepted")
	}
}

func TestMasterOriginRefusedWhenOptedOut(t *testing.T) {
	gw, ol, n := setup(t)
	ol.mu.Lock()
	ol.Loaded["llama3.2:1b"] = true
	ol.mu.Unlock()
	cycle(t, n)
	// Opted in: master work is served like any PUBLIC-mode work; public_network (not opted in) is not.
	n.Cfg.ServeMaster = true
	gw.Send(infoCmd("m-on", map[string]any{"origin": "master"}), EnvOpts{})
	gw.Send(infoCmd("pn-off", map[string]any{"origin": "public_network"}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("m-on") != nil && gw.Result("pn-off") != nil })
	if r := gw.Result("m-on"); r["ok"] != true {
		t.Fatalf("serve_master=true must serve: %v", r)
	}
	if r := gw.Result("pn-off"); r["ok"] == true {
		t.Fatalf("public_network served by default: %v", r)
	}
	n.Cfg.ServeMaster = false
	gw.Send(infoCmd("m-off", map[string]any{"origin": "master"}), EnvOpts{})
	gw.Send(infoCmd("own", map[string]any{}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("m-off") != nil && gw.Result("own") != nil })
	if r := gw.Result("m-off"); r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "origin_denied" {
		t.Fatalf("opted-out node ran master work: %v", r)
	}
	if r := gw.Result("own"); r["ok"] != true {
		t.Fatalf("the gateway's own work must be unaffected: %v", r)
	}
	// Opting in to the public network does not opt in to the master, and the other way round.
	if !n.originRefused(OriginMaster) || n.originRefused("") || n.originRefused("owner") {
		t.Fatal("originRefused mixes origins")
	}
}
