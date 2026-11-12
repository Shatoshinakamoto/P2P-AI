# Notes for 2026-11-12_133429Z_remote-gateway_3ee98e6

## 2026-11-12 13:37 UTC

Cloud stand-in for the PC remote-mode check: the Docker bridge address (a private host address) plays the LAN address. The paths under /home/user in setup.log are the cloud's generic user; the script now also redacts the checkout path as <repo> (after this run). The PC run (Docker Desktop, Git Bash, a real LAN address) is still to come.
