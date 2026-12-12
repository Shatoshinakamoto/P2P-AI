//go:build !windows

package node

// lab_broker_unix.go -- starts the offline-lab model broker (lab_broker.go) on a Unix socket.

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"
)

// startLabBroker serves the broker on cfg.LabInferSocket when it is set. SECURITY: the socket is
// created 0660 (umask 0117), a non-socket file at the path is refused (CWE-59, CWE-668).
func (n *Node) startLabBroker() error {
	sock := n.Cfg.LabInferSocket
	if sock == "" {
		return nil
	}
	if n.Cfg.LabInferModel == "" || n.Ol == nil {
		return errors.New("lab_infer_socket needs lab_infer_model and a local model server")
	}
	if fi, err := os.Lstat(sock); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return errors.New("lab_infer_socket exists and is not a socket")
		}
		_ = os.Remove(sock)
	}
	old := syscall.Umask(0o117)
	ln, err := net.Listen("unix", sock)
	syscall.Umask(old)
	if err != nil {
		return err
	}
	model := n.Cfg.LabInferModel
	b := &labBroker{now: time.Now, chat: func(ctx context.Context, msgs []any, maxTok int) (string, error) {
		var sb strings.Builder
		err := n.Ol.StreamCtx(ctx, model, map[string]any{"messages": msgs}, maxTok, func(c map[string]any) bool {
			if m, ok := c["message"].(map[string]any); ok {
				if s, ok := m["content"].(string); ok {
					sb.WriteString(s)
				}
			}
			return sb.Len() <= labBrokerMaxAnswer
		})
		return sb.String(), err
	}}
	srv := &http.Server{Handler: b, ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() { _ = srv.Serve(ln) }()
	log.Printf("lab broker: serving model %q to offline labs on %s", model, sock)
	return nil
}
