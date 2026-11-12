# Notes for 2026-11-12_181142Z_windows-vm-image_310b9f0

## 2026-11-12 18:11 UTC

An earlier, unrecorded try of this check built the local file without -buildvcs=false and got a different SHA-256 (0777b31b...), because a build inside a git checkout stamps the commit into the program while the Dockerfile's /src has no .git. The Dockerfile now passes -buildvcs=false explicitly and the image was rebuilt before this run. The same try showed that the module's go.mod (go 1.22) makes the program keep Go 1.22's GODEBUG defaults (for example tlssha1=1, rsa1024min=0, tlsmlkem=0); that was reported to the project as a separate hardening item.
