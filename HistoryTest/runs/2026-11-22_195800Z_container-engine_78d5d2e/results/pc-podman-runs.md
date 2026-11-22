# PC: volunteer setup on Podman's Windows (WSL) machine, 2026-11-22

Collected from D:\p2p-ai-ci\podman\logs (setup.log 1008 B, setup2.log 818 B, setup3.log 18930 B). Image build lines
removed (pip/apt/STEP output); every setup, error and compose line kept. Machine: podman machine init --cpus 4
--memory 6144 --disk-size 60, rootless (default). Compose provider: Docker Desktop's docker-compose.exe v5.6.1.

## Engine
podman version 5.8.10
rootless=true remote=true kernel=6.18.58.1-microsoft-standard-WSL2

## Run 1 (main 680f3134, 19:58Z)
setup: container engine: podman (podman)
Error: preparing container ... for attach: container uses ID mappings (... ContainerID:0x3e8, HostID:0x0, Size:0x1 ...), but doesn't map UID 197609
setup: creating the gateway certificate failed
setup rc=4

## Run 2 (branch, first fix: no --user with keep-id, 20:00Z)
gencert: wrote /certs/ca/ca.pem (trust this) and /certs/server/
chmod: /certs/server: Operation not permitted
setup: setting the modes of the gateway certificate files failed
setup rc=4

Inspection: in the VM, D:\ is a 9p drvfs mount (uid=1000,gid=1000, no metadata); every file under tls/ reads 0777.

## Run 3 (5db8915c: helpers keep the image user on podman machine, drive-set modes accepted, 20:02Z)
gencert: wrote /certs/ca/ca.pem (trust this) and /certs/server/
chmod: /certs/server: Operation not permitted
setup: note: on podman machine, tls/ is protected by this folder's own permissions on the host, not Linux modes
setup: role both; mode local; Ollama mock; profiles gateway,linux; files written in .../deploy/volunteer
(all images built; volumes and 3 networks created; 4 containers created)
Container p2p-volunteer-gateway-1 Starting
Container p2p-volunteer-ollama-mock-1 Starting
Error response from daemon: crun: open `memory.max` for writing: No such file or directory: OCI runtime attempted to invoke a command that was not found
setup: the stack did not become healthy (podman compose ps; podman compose logs)
setup rc=4

## Cgroups inside the machine (podman machine ssh)
/sys/fs/cgroup/cgroup.controllers: cpuset cpu io memory hugetlb pids rdma
/proc/self/cgroup: 0::/non-systemd/user.slice/user-1000.slice/session-c37.scope (no controllers on any level)
podman info: CgroupManager=cgroupfs CgroupsVersion=v2 CgroupControllers=[]
Writing +memory to the non-systemd levels' cgroup.subtree_control: no such file (not real cgroups). No fix in the VM.

## Afterwards
podman machine stop: Machine "podman-machine-default" stopped successfully.
Fix added (not run on the PC yet): setup stops with exit 3 before building when rootless Podman lacks the memory,
pids or cpu controller.

## Correction found the same day
The cloud test machine's rootless Podman (2026-11-21 run) reports v=v1 mgr=cgroupfs ctrl=[]: its containers ran
without the stack's resource limits (rootless cgroup v1 drops them with a warning).
