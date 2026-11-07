package node

import (
	"encoding/base64"
	"testing"
)

func TestWorkspaceCommandsDispatch(t *testing.T) {
	gw, _, n := setup(t)
	defer n.Shutdown()
	if err := n.Register(); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Workspaces.Acquire("ws-acq"); err != nil {
		t.Fatal(err)
	}
	env := gw.Envelope(cmd("w1", "workspace_acquire", map[string]any{"workspace_id": "ws-acq"}), EnvOpts{})
	n.HandleEnvelope(&env)
	if got := gw.Result("w1"); got == nil || got["ok"] != true || gw.Result("w1")["workspace_id"] != "ws-acq" {
		t.Fatalf("acquire result = %#v", gw.Result("w1"))
	}
	if err := n.Workspaces.Write("ws-acq", "demo.txt", []byte("hello"), false, 0); err != nil {
		t.Fatal(err)
	}
	env = gw.Envelope(cmd("w2", "workspace_read", map[string]any{"workspace_id": "ws-acq", "path": "demo.txt", "max_bytes": 1024}), EnvOpts{})
	n.HandleEnvelope(&env)
	res := gw.Result("w2")
	if res == nil || res["ok"] != true {
		t.Fatalf("read result = %#v", res)
	}
	data, err := base64.StdEncoding.DecodeString(res["content_b64"].(string))
	if err != nil || string(data) != "hello" {
		t.Fatalf("read content = %s %v", string(data), err)
	}
	env = gw.Envelope(cmd("w3", "workspace_list", map[string]any{"workspace_id": "ws-acq", "path": "."}), EnvOpts{})
	n.HandleEnvelope(&env)
	res = gw.Result("w3")
	if res == nil || res["count"] != float64(1) {
		t.Fatalf("list = %#v", res)
	}
}
