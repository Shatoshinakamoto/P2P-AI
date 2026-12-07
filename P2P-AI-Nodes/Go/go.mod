module github.com/shatoshinakamoto/p2p-ai-nodes/go

go 1.27.0

require (
	github.com/quic-go/quic-go v0.65.0
	// golang.org/x/net/dns/dnsmessage: the LAN discovery DNS parser and builder (lanfind/, 2026-12-07).
	golang.org/x/net v0.62.0
	// golang.org/x/sys/windows: AppContainer start of the workspace toolkit (internal/node/toolhost_windows.go).
	golang.org/x/sys v0.50.0
)

require golang.org/x/crypto v0.59.0 // indirect

toolchain go1.27.4
