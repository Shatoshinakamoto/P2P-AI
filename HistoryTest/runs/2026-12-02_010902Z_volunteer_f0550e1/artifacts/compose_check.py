"""Generate a stack with setup.sh --also-join (stub engine) and render it with the real `docker compose config`."""
import json, os, subprocess, sys
sys.path.insert(0, os.path.join(os.getcwd(), "scripts"))
import test_volunteer_upstreams as t
c = t.Upstreams("test_join_file"); c.setUp()
r = c.node("--also-join", str(c.join))
assert r.returncode == 0, r.stderr
out = subprocess.run(["docker", "compose", "config", "--format", "json"], cwd=c.dir, capture_output=True, text=True)
assert out.returncode == 0, out.stderr
d = json.loads(out.stdout)
n = d["services"]["p2p-node"]
secrets = [REDACTED:secret]"source"] for s in n["secrets"])
env = {k: v for k, v in n["environment"].items() if "UPSTREAM" in k or "HELP_DEV" in k}
targets = d["services"]["gateway-relay"]["environment"]["P2P_EGRESS_GATEWAY_TARGETS"]
print("node secrets:", secrets); print("node env:", env); print("relay targets:", targets)
assert secrets == ["enroll_token"] + [f"upstream_token_{i}" for i in range(1, 8)]
assert env["P2P_NODE_UPSTREAMS_FILE"] == "/gateway/upstreams.json"
assert targets == "gw.example.org:8090,gw2.example.org:8090"
print("compose config: OK")
