# Podman internal network: can a container reach the host? (2026-11-21, Podman 5.6, nested)

Listener: `nc -l -p 9999` in a container with `--network host` (the Podman host's own network namespace).

## Rootful (root inside quay.io/podman/stable:v5.6)
* `podman network create --internal --opt com.docker.network.bridge.inhibit_ipv4=true t_inh`
  -> `Error: unsupported bridge network option com.docker.network.bridge.inhibit_ipv4`
* `podman network create --internal t_int` -> Internal=true, Options={}, gateway [REDACTED:private-ip] (on the host bridge)
* From a container on t_int: `nc -w3 [REDACTED:private-ip] 9999` -> **REACHED_HOST** (got the listener's reply)
* From a container on t_int: route `[REDACTED:private-ip]/24 dev eth0` only; 1.1.1.1 -> Network unreachable (no internet)

## Rootless (user "podman", pasta)
`podman info`: rootless=true net=pasta. Network `r_int` (--internal), gateway [REDACTED:private-ip] (inside Podman's rootless netns).
From a container on r_int:
* [REDACTED:private-ip]:9999 -> blocked
* 192.0.2.2:9999 (host address) -> blocked
* 169.254.1.2:9999 -> blocked
* host.containers.internal:9999 -> blocked

Positive control (shows the listener is reachable when host access is mapped on purpose):
* `--network pasta:--map-host-loopback=169.254.1.2`, `nc 169.254.1.2 9999` -> **REACHED**

Conclusion: on Podman, internal networks are safe from host services only when Podman runs rootless.
setup.sh therefore refuses rootful Podman (exit 5) and allows rootless.
