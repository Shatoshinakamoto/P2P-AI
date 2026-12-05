package node

// model_info.go — the `model_info` command (NODE-SPEC 3.2 "Model metadata"): a small, allow-listed record of a loaded
// model's metadata from the backend's /api/show, so the gateway's POST /api/show can describe models that live only on
// contributor nodes (family, size, quantization, capabilities, context length).
//
// Inputs: a verified `model_info{request_id, model_digest, origin?}` (gateway-signed, still validated here).
// Outputs: `command_result{ok:true, model_info:{details{...}, model_info{...}, capabilities[], licence_hint?}}`.
// licence_hint (LIC-7, 2026-12-05) is a NEXUS backend's licence report reduced to registry-shaped ids; the gateway shows
// it as advisory only.
// Trust boundary: the backend's answer is untrusted (a shared or remote Ollama). It is read through a bound and reduced to
// an allow-list; the template, parameters, modelfile, license and tokenizer data are never sent (they can name paths on
// this machine and are large; CWE-200, CWE-400).
//
// Security controls:
//   - the same policy as run_inference (HandleCommand: mode, origin, allow-list, the model must be loaded, limits), so
//     metadata is never a way to learn about a model a chat could not use (NIST AC-3);
//   - request_id pattern; at most modelInfoMaxRunning commands at once, off the heartbeat loop, 10 s deadline (CWE-770);
//   - the backend's answer: at most 4 MiB, then only allow-listed keys with allow-listed shapes (CWE-20, CWE-116);
//   - fixed error messages; nothing of the backend's error is echoed (CWE-209).
// Dependencies: standard library only.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"regexp"
	"time"
)

const (
	modelInfoFeature    = "model_info_v1" // listed in capabilities `features` (NODE-SPEC 3.2)
	modelInfoMaxBytes   = 4 << 20         // backend /api/show answer bound (CWE-400)
	modelInfoMaxRunning = 2               // concurrent model_info commands (CWE-770)
	modelInfoMaxEntries = 16
)

// modelInfoTimeout is the backend deadline of one model_info request; a variable only so tests can shorten it.
var modelInfoTimeout = 10 * time.Second

// modelInfoSem bounds concurrent model_info commands across the node.
var modelInfoSem = make(chan struct{}, modelInfoMaxRunning)

var (
	miFormatRe = regexp.MustCompile(`^[a-z0-9_]{1,16}$`)
	miFamilyRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
	miSizeRe   = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,3})?[KMBT]?$`)
	miQuantRe  = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
	miArchRe   = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	miKeyRe    = regexp.MustCompile(`^[a-z0-9_-]{1,32}\.(context_length|embedding_length|block_count|` +
		`attention\.head_count|attention\.head_count_kv|feed_forward_length|vocab_size)$`)
)

var miCapabilities = map[string]bool{"completion": true, "tools": true, "insert": true, "vision": true,
	"embedding": true, "thinking": true}

// handleModelInfo answers a policy-checked model_info command for the loaded model `name` in the background.
//
// Preconditions: HandleCommand verified the envelope and applied the run_inference policy to the body.
func (n *Node) handleModelInfo(cid string, body map[string]any, name string) {
	if !embedIDRe.MatchString(str(body, "request_id")) {
		n.result(cid, false, "invalid_argument", "bad request_id", nil)
		return
	}
	if n.stopping() {
		n.result(cid, false, "unavailable", "shutting down", nil)
		return
	}
	select {
	case modelInfoSem <- struct{}{}:
	default:
		n.result(cid, false, "resource_exhausted", "busy", nil)
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		defer func() { <-modelInfoSem }()
		raw, err := n.Ol.Show(name, modelInfoTimeout)
		if err != nil {
			n.result(cid, false, "unavailable", "backend unavailable", nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"model_info": reduceModelInfo(raw)})
	}()
}

// reduceModelInfo keeps the allow-listed parts of a backend /api/show answer:
// details{format, family, families[], parameter_size, quantization_level},
// model_info{"general.architecture", "general.parameter_count", "<arch>.<numeric field>"} and capabilities[].
// SECURITY: untrusted backend output (CWE-20, CWE-116); the gateway checks the same rules again.
func reduceModelInfo(in map[string]any) map[string]any {
	details := map[string]any{}
	if d, isMap := in["details"].(map[string]any); isMap {
		for key, re := range map[string]*regexp.Regexp{"format": miFormatRe, "family": miFamilyRe,
			"parameter_size": miSizeRe, "quantization_level": miQuantRe} {
			if s, isStr := d[key].(string); isStr && re.MatchString(s) {
				details[key] = s
			}
		}
		if list, isList := d["families"].([]any); isList {
			fams := []string{}
			for _, x := range list {
				if s, isStr := x.(string); isStr && miFamilyRe.MatchString(s) && len(fams) < 8 {
					fams = append(fams, s)
				}
			}
			if len(fams) > 0 {
				details["families"] = fams
			}
		}
	}
	info := map[string]any{}
	if m, isMap := in["model_info"].(map[string]any); isMap {
		for key, val := range m {
			if len(info) >= modelInfoMaxEntries {
				break
			}
			switch {
			case key == "general.architecture":
				if s, isStr := val.(string); isStr && miArchRe.MatchString(s) {
					info[key] = s
				}
			case key == "general.parameter_count" || miKeyRe.MatchString(key):
				if f, isNum := val.(float64); isNum && f >= 0 && f < 1<<53 && f == math.Trunc(f) {
					info[key] = f
				}
			}
		}
	}
	caps := []string{}
	if list, isList := in["capabilities"].([]any); isList {
		seen := map[string]bool{}
		for _, x := range list {
			if s, isStr := x.(string); isStr && miCapabilities[s] && !seen[s] {
				seen[s] = true
				caps = append(caps, s)
			}
		}
	}
	out := map[string]any{"details": details, "model_info": info, "capabilities": caps}
	if hint := reduceLicenceHint(in["nexus_licence"]); hint != nil {
		out["licence_hint"] = hint
	}
	return out
}

// miLicenceIdRe is the shape of a licence registry id ("apache-2.0", "llama3.1", "openrail++", "unknown") or the
// word "composite". The node does not carry the registry: the gateway checks every id against it (LIC-7).
var miLicenceIdRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.+-]{0,63}$`)

// miLicenceSources are the evidence classes a NEXUS backend reports (nexus-engine licence_detect.rs).
var miLicenceSources = map[string]bool{"nxm_component": true, "weight_header": true, "model_card": true,
	"ollama_layer": true, "licence_file": true, "package_manifest": true}

// reduceLicenceHint keeps the allow-listed parts of a NEXUS backend's `nexus_licence` report (LIC-7):
// {id, source?, conflict?, components[]{component, licence}} with registry-shaped ids, at most modelInfoMaxEntries
// components. Anything else (raw licence text, paths, extra keys) is dropped. It is a hint the gateway shows as
// advisory; the node never decides routing. SECURITY: untrusted backend output (CWE-20, CWE-116, CWE-200).
func reduceLicenceHint(v any) map[string]any {
	in, isMap := v.(map[string]any)
	if !isMap {
		return nil
	}
	id, isStr := in["id"].(string)
	if !isStr || !miLicenceIdRe.MatchString(id) {
		return nil
	}
	out := map[string]any{"id": id}
	if src, isStr := in["source"].(string); isStr && miLicenceSources[src] {
		out["source"] = src
	}
	if c, isBool := in["conflict"].(bool); isBool && c {
		out["conflict"] = true
	}
	if list, isList := in["components"].([]any); isList && len(list) > 0 {
		comps := []map[string]any{}
		for _, x := range list {
			if len(comps) >= modelInfoMaxEntries {
				break
			}
			c, isMap := x.(map[string]any)
			if !isMap {
				continue
			}
			cid, ok1 := c["component"].(string)
			lic, ok2 := c["licence"].(string)
			if ok1 && ok2 && miFamilyRe.MatchString(cid) && miLicenceIdRe.MatchString(lic) {
				comps = append(comps, map[string]any{"component": cid, "licence": lic})
			}
		}
		if len(comps) > 0 {
			out["components"] = comps
		}
	}
	return out
}

// Show calls the backend's /api/show for name with a deadline. SECURITY: the answer is read through
// modelInfoMaxBytes (CWE-400) and decoded with encoding/json only.
func (o *Ollama) Show(name string, timeout time.Duration) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	res, err := o.c.doCtx(ctx, "POST", "/api/show", map[string]any{"model": name}, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, modelInfoMaxBytes+1))
	if err != nil || len(data) > modelInfoMaxBytes {
		return nil, errBadResponse
	}
	if res.StatusCode >= 300 {
		return nil, &HTTPError{res.StatusCode}
	}
	var out map[string]any
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&out); err != nil {
		return nil, errBadResponse
	}
	return out, nil
}
