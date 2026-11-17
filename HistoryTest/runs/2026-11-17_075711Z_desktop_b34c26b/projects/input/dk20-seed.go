// dk20-seed: sets up the Missions window check on the PC's throwaway gateway (127.0.0.1:18443 only).
// With the admin key it makes a user key; with that user key it makes a project, switches its Auto Improve on and
// starts one Auto Improve mission, so the desktop app's Missions page has a mission another key started.
// Usage: dk20-seed.exe CA_PEM ADMIN_KEY_FILE. TLS is verified with the run's own CA (CWE-295); keys are read from
// files or kept in memory and never printed (CWE-532). Prints only the mission id.
package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	pem, err := os.ReadFile(os.Args[1])
	must(err)
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		must(fmt.Errorf("bad CA file"))
	}
	ak, err := os.ReadFile(os.Args[2])
	must(err)
	c := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	call := func(method, path, key string, body any) map[string]any {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, "https://127.0.0.1:18443"+path, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.Do(req)
		must(err)
		defer res.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(res.Body).Decode(&out)
		if res.StatusCode >= 300 {
			must(fmt.Errorf("%s %s: %d", method, path, res.StatusCode))
		}
		return out
	}
	admin := strings.TrimSpace(string(ak))
	uk, _ := call("POST", "/v1/admin/keys", admin, map[string]any{"name": "dk20-user", "role": "user"})["key"].(string)
	pid, _ := call("POST", "/v1/projects", uk, map[string]any{"name": "dk20 window check"})["id"].(string)
	call("PUT", "/v1/projects/"+pid+"/experimental", uk, map[string]any{"auto_improve": true})
	for _, goal := range []string{"Suggest one small improvement to the README", "Find one test that could be faster"} {
		m := call("POST", "/v1/missions", uk, map[string]any{"kind": "improve", "project_id": pid, "goal": goal, "model": "live-test:1b", "interval_s": 86400})
		fmt.Println("mission", m["id"])
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "dk20-seed:", err)
		os.Exit(1)
	}
}
