//go:build windows

package node

// lab_broker_windows.go -- offline labs run on Linux container runners only (ADR-063 L6), so a
// Windows node does not serve the lab model broker.

import "errors"

func (n *Node) startLabBroker() error {
	if n.Cfg.LabInferSocket != "" {
		return errors.New("lab_infer_socket is not supported on Windows (offline labs need a Linux container runner)")
	}
	return nil
}
