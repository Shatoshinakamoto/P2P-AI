# Notes for 2026-11-16_070124Z_peer-node_d194c90

## 2026-11-16 07:01 UTC

The 2 skips are SetupPs1Relay (setup.ps1 relay checks): this container has Docker Compose but no Docker daemon to run the pinned PowerShell 7 image. This change does not touch setup.ps1. test_node_dns_opt.py 5/5, test_peer_node_relay.py 10 pass + 2 skip, test_volunteer_roles.py 10/10.
