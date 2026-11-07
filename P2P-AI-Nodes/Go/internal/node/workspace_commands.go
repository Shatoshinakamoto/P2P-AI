package node

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
)

func (n *Node) handleWorkspaceCommand(cid, typ string, body map[string]any) {
	if n.Workspaces == nil {
		n.result(cid, false, "internal", "workspace unavailable", nil)
		return
	}
	switch typ {
	case "workspace_acquire":
		id := str(body, "workspace_id")
		if id == "" {
			var b [16]byte
			if _, err := rand.Read(b[:]); err != nil {
				n.result(cid, false, "internal", "workspace unavailable", nil)
				return
			}
			id = hex.EncodeToString(b[:])
		}
		ws, err := n.Workspaces.Acquire(id)
		if err != nil {
			n.result(cid, false, "invalid_argument", err.Error(), nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"workspace_id": ws})
	case "workspace_list":
		wsID := str(body, "workspace_id")
		limit := intField(body, "limit", 200)
		entries, err := n.Workspaces.List(wsID, str(body, "path"), limit)
		if err != nil {
			n.result(cid, false, "invalid_argument", err.Error(), nil)
			return
		}
		out := make([]map[string]any, 0, len(entries))
		for _, e := range entries {
			out = append(out, map[string]any{"name": e.Name, "path": e.Path, "is_dir": e.IsDir, "size": e.Size, "mode": e.Mode})
		}
		n.result(cid, true, "", "", map[string]any{"workspace_id": wsID, "entries": out, "count": len(out)})
	case "workspace_read":
		wsID := str(body, "workspace_id")
		maxBytes := intField(body, "max_bytes", 256*1024)
		data, size, err := n.Workspaces.Read(wsID, str(body, "path"), maxBytes)
		if err != nil {
			n.result(cid, false, "invalid_argument", err.Error(), nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"workspace_id": wsID, "content_b64": base64.StdEncoding.EncodeToString([]byte(data)), "bytes": size})
	case "workspace_write":
		wsID := str(body, "workspace_id")
		data := []byte(str(body, "content"))
		if b64 := str(body, "content_b64"); b64 != "" {
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				n.result(cid, false, "invalid_argument", "invalid base64 content", nil)
				return
			}
			data = raw
		}
		if err := n.Workspaces.Write(wsID, str(body, "path"), data, boolField(body, "append"), int64(intField(body, "max_bytes", 0))); err != nil {
			n.result(cid, false, "invalid_argument", err.Error(), nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"workspace_id": str(body, "workspace_id"), "path": str(body, "path"), "bytes": len(data)})
	case "workspace_search":
		hits, err := n.Workspaces.Search(str(body, "workspace_id"), str(body, "path"), str(body, "query"), intField(body, "limit", 50))
		if err != nil {
			n.result(cid, false, "invalid_argument", err.Error(), nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"hits": hits, "count": len(hits)})
	case "workspace_remove":
		if err := n.Workspaces.Remove(str(body, "workspace_id"), str(body, "path")); err != nil {
			n.result(cid, false, "invalid_argument", err.Error(), nil)
			return
		}
		n.result(cid, true, "", "", nil)
	case "archive_extract":
		wsID := str(body, "workspace_id")
		opts := DefaultExtractOptions()
		if target := str(body, "target"); target != "" {
			opts.Target = target
		}
		archive, err := base64.StdEncoding.DecodeString(str(body, "archive_b64"))
		if err != nil {
			n.result(cid, false, "invalid_argument", "invalid archive base64", nil)
			return
		}
		manifest, err := n.Workspaces.ExtractZipBytes(wsID, archive, opts)
		if err != nil {
			n.result(cid, false, "invalid_argument", err.Error(), nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"workspace_id": wsID, "files": manifest.Files, "count": len(manifest.Files)})
	case "archive_create":
		wsID := str(body, "workspace_id")
		base := str(body, "path")
		if base == "" {
			base = "."
		}
		out, err := n.Workspaces.CreateZip(wsID, base)
		if err != nil {
			n.result(cid, false, "internal", err.Error(), nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"workspace_id": wsID, "artifact_path": out})
	case "workspace_status":
		wsID := str(body, "workspace_id")
		entries, err := n.Workspaces.List(wsID, ".", 200)
		if err != nil {
			n.result(cid, false, "invalid_argument", err.Error(), nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"workspace_id": wsID, "entries": entries, "count": len(entries)})
	default:
		n.result(cid, false, "invalid_argument", "unknown workspace command", nil)
	}
}

func intField(m map[string]any, key string, fallback int) int {
	switch v := m[key].(type) {
	case float64:
		if v != float64(int(v)) {
			return fallback
		}
		return int(v)
	case int:
		return v
	case json.Number:
		if f, err := v.Float64(); err == nil && f == float64(int(f)) {
			return int(f)
		}
	}
	return fallback
}

func boolField(m map[string]any, key string) bool {
	b, _ := m[key].(bool)
	return b
}
