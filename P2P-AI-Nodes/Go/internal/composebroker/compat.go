// Package composebroker is the compose broker of a volunteer node (docs/features/compose-broker.md; design:
// docs/features/node-net-compose-desktop-design.md, part B.2). It is the only part of the node stack that talks to
// a Docker engine: it takes a gateway-signed compose_up_test command (forwarded unchanged by the node over a Unix
// socket), checks the compose document again with the gateway's allow-list (policy.go, a copy of the gateway's
// compose_policy.go), starts the stack on isolated networks under a unique label, runs one check, returns states,
// exit codes and bounded logs, and removes every container, network and volume it made.
//
// compat.go holds the two small helpers policy.go expects from the gateway package (Map and itoa), so policy.go can
// stay byte-for-byte the gateway's file apart from its package line (policy_sync_test.go checks that).
//
// Dependencies: Go standard library only.
package composebroker

import "strconv"

// Map is a decoded JSON object, as in the gateway package.
type Map = map[string]any

// itoa formats n in decimal (the gateway's helper of the same name).
func itoa(n int) string { return strconv.Itoa(n) }
