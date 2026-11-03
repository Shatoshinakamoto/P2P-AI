"""Unit/integration tests for NodeBridge (in-process; no network beyond loopback test servers).

Covers: config validation, HMAC verification (timestamp window, replay), bounded gzip, node hello/auth (Ed25519),
allow-list, gateway registration (vendor-neutral kind/VRAM + operator profiles), and the full
gateway -> bridge -> simulated node -> gateway inference round trip including signed-command verification.
SECURITY: all keys/tokens are random test values; nothing is read from the environment.
"""
import asyncio
import base64
import gzip
import hashlib
import hmac
import json
import os
import struct
import time

import pytest
from aiohttp import web
from aiohttp.test_utils import TestClient, TestServer
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

from p2p_nodebridge.bridge import Bridge, Config, ConfigError, Identity, auth_bytes, envelope_bytes, verify_ed25519

ENROLL = "enroll-token-0123456789"
SIGN = "signing-key-0123456789"
GB = 1024 ** 3


def run(coro):
    return asyncio.run(coro)


def cfg(**kw):
    base = dict(listen="127.0.0.1:0", gateway_url="http://127.0.0.1:1", enroll_token=ENROLL, signing_key=SIGN, endpoint_base="http://127.0.0.1:9")
    base.update(kw)
    return Config(**base)


def sign_gw(body: bytes, key=SIGN, ts=None, nonce=None):
    ts = str(int(time.time()) if ts is None else ts)
    nonce = nonce or os.urandom(8).hex()
    mac = hmac.new(key.encode(), f"{ts}.{nonce}.{hashlib.sha256(body).hexdigest()}".encode(), hashlib.sha256).hexdigest()
    return {"X-P2P-Timestamp": ts, "X-P2P-Nonce": nonce, "X-P2P-Signature": mac}


class FakeGateway:
    def __init__(self):
        self.registered, self.heartbeats = [], []

    def app(self):
        a = web.Application()

        async def reg(request):
            assert request.headers["Authorization"] == "Bearer " + ENROLL
            self.registered.append(await request.json())
            return web.json_response({"node_id": "n1", "node_token": "tok", "cluster": "edge"}, status=201)

        async def hb(request):
            self.heartbeats.append(await request.json())
            return web.json_response({"ok": True})

        a.add_routes([web.post("/v1/nodes/register", reg), web.post("/v1/nodes/heartbeat", hb)])
        return a


class SimNode:
    """Minimal NODE-SPEC node: Ed25519 identity, hello/auth, capabilities, heartbeat polling."""

    def __init__(self, client: TestClient, gateway_id="p2p-gateway", name="sim-node"):
        self.c, self.gid, self.name = client, gateway_id, name
        self.key = Ed25519PrivateKey.generate()
        self.pub = self.key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
        self.peer_id = hashlib.sha256(self.pub).hexdigest()[:40]
        self.tok = ""

    async def connect(self, devices=None, bad_sig=False, peer_id=None):
        cn = os.urandom(32)
        r = await self.c.post("/v1/node/hello", json={"protocol_version": 1, "client_nonce_hex": cn.hex(), "identity": {
            "peer_id": peer_id or self.peer_id, "public_key_hex": self.pub.hex(), "key_algorithm": "ed25519"}})
        if r.status != 200:
            return r.status
        sn = bytes.fromhex((await r.json())["server_nonce_hex"])
        sig = self.key.sign(auth_bytes(cn, sn, self.gid))
        if bad_sig:
            sig = bytes(64)
        r = await self.c.post("/v1/node/auth", json={"peer_id": self.peer_id, "signature_hex": sig.hex()})
        if r.status != 200:
            return r.status
        self.tok = (await r.json())["session_token"]
        r = await self.c.post("/v1/node/capabilities", headers=self.h(), json={
            "peer_id": self.peer_id, "node_name": self.name, "cpu_cores": 8, "system_ram_bytes": 32 * GB,
            "devices": devices or [], "loaded": [{"name": "m:1b", "digest": "ab" * 32}]})
        return r.status

    def h(self):
        return {"Authorization": "Bearer " + self.tok}

    async def beat(self):
        r = await self.c.post("/v1/node/heartbeat", headers=self.h(), json={"status": {"active_jobs": 0, "loaded": [{"name": "m:1b", "digest": "ab" * 32}]}})
        return (await r.json())["commands"]


async def started(bridge_cfg, gw=None):
    gwsrv = None
    if gw is not None:
        gwsrv = TestServer(gw.app())
        await gwsrv.start_server()
        bridge_cfg.gateway_url = str(gwsrv.make_url("")).rstrip("/")
    b = Bridge(bridge_cfg, Identity(os.urandom(32)))
    c = TestClient(TestServer(b.app()))
    await c.start_server()
    return b, c, gwsrv


# ------------------------------------------------------------------ config
def test_config_requires_strong_enroll_token_and_http_url():
    base = {"BRIDGE_GATEWAY_URL": "http://g", "BRIDGE_ENROLL_TOKEN": ENROLL}
    assert Config.from_env(base).gateway_url == "http://g"
    with pytest.raises(ConfigError):
        Config.from_env({**base, "BRIDGE_ENROLL_TOKEN": "short"})
    with pytest.raises(ConfigError):
        Config.from_env({**base, "BRIDGE_GATEWAY_URL": "ftp://g"})


def test_config_non_loopback_requires_signing_key():
    base = {"BRIDGE_GATEWAY_URL": "http://g", "BRIDGE_ENROLL_TOKEN": ENROLL, "BRIDGE_LISTEN": "0.0.0.0:8090"}
    with pytest.raises(ConfigError):
        Config.from_env(base)
    assert Config.from_env({**base, "BRIDGE_SIGNING_KEY": SIGN}).signing_key == SIGN


def test_config_node_profiles_validated():
    base = {"BRIDGE_GATEWAY_URL": "http://g", "BRIDGE_ENROLL_TOKEN": ENROLL}
    c = Config.from_env({**base, "BRIDGE_NODE_PROFILES": json.dumps({"a": {"kind": "distributed", "vram_gb": 0}})})
    assert c.node_profiles["a"]["kind"] == "distributed"
    with pytest.raises(ConfigError):
        Config.from_env({**base, "BRIDGE_NODE_PROFILES": json.dumps({"a": {"kind": "quantum"}})})


# ------------------------------------------------------------------ HMAC / gzip
def test_gateway_hmac_accepts_valid_rejects_forged_stale_and_replayed():
    async def go():
        b, c, _ = await started(cfg())
        body = b'{"model":"m:1b","messages":[]}'
        try:
            for hdrs, want in [
                (sign_gw(body, key="wrong-key-000000000000"), 401),
                (sign_gw(body, ts=int(time.time()) - 3600), 401),
                ({}, 401),
            ]:
                r = await c.post("/n/nope/api/chat", data=body, headers=hdrs)
                assert r.status == want
            good = sign_gw(body)
            r = await c.post("/n/nope/api/chat", data=body, headers=good)
            assert r.status == 503  # signature OK, node unknown/offline
            r = await c.post("/n/nope/api/chat", data=body, headers=good)
            assert r.status == 401  # SECURITY: replayed nonce rejected
        finally:
            await c.close()
    run(go())


def test_gunzip_is_bounded():
    assert Bridge._gunzip(gzip.compress(b"x" * 1000)) == b"x" * 1000
    with pytest.raises(ValueError):
        Bridge._gunzip(gzip.compress(b"\0" * (9 * 1024 * 1024)))


def test_gzip_signed_body_is_verified_on_uncompressed_bytes():
    async def go():
        b, c, _ = await started(cfg())
        body = json.dumps({"model": "m", "messages": [{"role": "user", "content": "hi " * 500}]}).encode()
        try:
            r = await c.post("/n/nope/api/chat", data=gzip.compress(body), headers={**sign_gw(body), "Content-Encoding": "gzip"})
            assert r.status == 503  # signature over uncompressed bytes accepted
            r = await c.post("/n/nope/api/chat", data=gzip.compress(body), headers={**sign_gw(b"other"), "Content-Encoding": "gzip"})
            assert r.status == 401
        finally:
            await c.close()
    run(go())


# ------------------------------------------------------------------ node auth
def test_hello_auth_rejections_and_allowlist():
    async def go():
        gw = FakeGateway()
        b, c, srv = await started(cfg(), gw)
        try:
            n = SimNode(c)
            assert await n.connect(bad_sig=True) == 401
            assert await SimNode(c).connect(peer_id="f" * 40) == 400
            assert (await c.post("/v1/node/heartbeat", json={})).status == 401
            assert await n.connect() == 200
            b.cfg.allowed_peers = ["0" * 40]
            assert await SimNode(c).connect() == 403
        finally:
            await c.close()
            await srv.close()
    run(go())


# ------------------------------------------------------------------ vendor-neutral registration
@pytest.mark.parametrize("devices,kind,vram", [
    ([], "cpu", 0),
    ([{"vendor": "nvidia", "vram_total_bytes": 24 * GB}], "gpu", 24),
    ([{"vendor": "amd", "vram_total_bytes": 16 * GB}, {"vendor": "amd", "vram_total_bytes": 8 * GB}], "gpu", 16),
    ([{"vendor": "intel", "vram_total_bytes": 8 * GB}], "gpu", 8),
])
def test_registration_is_vendor_neutral(devices, kind, vram):
    async def go():
        gw = FakeGateway()
        b, c, srv = await started(cfg(), gw)
        try:
            n = SimNode(c)
            assert await n.connect(devices=devices) == 200
            reg = gw.registered[-1]
            assert reg["kind"] == kind and reg["vram_gb"] == vram and reg["accepts_gzip"] is True
            assert reg["accelerator"].get("vendor", "") == (devices[0]["vendor"] if devices else "")
        finally:
            await c.close()
            await srv.close()
    run(go())


def test_amd_rocm_device_reported_with_backend_and_driver():
    async def go():
        gw = FakeGateway()
        b, c, srv = await started(cfg(), gw)
        try:
            n = SimNode(c)
            dev = [{"vendor": "amd", "model": "Radeon RX 7900 XTX", "backend": "rocm", "driver": "6.1", "vram_total_bytes": 24 * GB}]
            assert await n.connect(devices=dev) == 200
            reg = gw.registered[-1]
            assert reg["accelerator"] == {"vendor": "amd", "backend": "rocm", "name": "Radeon RX 7900 XTX", "driver": "6.1"}
            assert reg["vram_gb"] == 24 and reg["kind"] == "gpu"
        finally:
            await c.close()
            await srv.close()
    run(go())


def test_operator_profile_places_node_in_distributed_cluster():
    async def go():
        gw = FakeGateway()
        b, c, srv = await started(cfg(node_profiles={"sim-node": {"kind": "distributed", "vram_gb": 48.0}}), gw)
        try:
            assert await SimNode(c).connect() == 200
            assert gw.registered[-1]["kind"] == "distributed" and gw.registered[-1]["vram_gb"] == 48.0
        finally:
            await c.close()
            await srv.close()
    run(go())


# ------------------------------------------------------------------ inference round trip
def test_inference_round_trip_with_signed_command_and_audit():
    async def go():
        gw = FakeGateway()
        b, c, srv = await started(cfg(), gw)
        try:
            n = SimNode(c)
            assert await n.connect() == 200
            body = json.dumps({"model": "m:1b", "stream": False, "options": {"num_predict": 5}, "messages": [
                {"role": "system", "content": "Untrusted notes from lower-tier helpers: x"}, {"role": "user", "content": "hello"}]}).encode()
            req = asyncio.create_task(c.post(f"/n/{n.peer_id}/api/chat", data=body, headers=sign_gw(body)))
            cmds = []
            for _ in range(50):
                cmds = await n.beat()
                if cmds:
                    break
                await asyncio.sleep(0.05)
            assert len(cmds) == 1
            env = cmds[0]
            payload = base64.b64decode(env["payload_b64"])
            # SECURITY: the command carries a valid bridge Ed25519 signature bound to gateway id + expiry
            assert verify_ed25519(b.ident.public, envelope_bytes(env["gateway_id"], env["issued_at_unix"], env["expires_at_unix"],
                                                                 bytes.fromhex(env["nonce_hex"]), payload), bytes.fromhex(env["signature_hex"]))
            cmd = json.loads(payload)
            assert cmd["type"] == "run_inference" and cmd["run_inference"]["model_digest"] == "ab" * 32
            assert cmd["run_inference"]["options"] == {"max_tokens": 5}
            jid = cmd["run_inference"]["job_id"]
            await c.post("/v1/node/command_result", headers=n.h(), json={"command_id": cmd["command_id"], "ok": True})
            await c.post("/v1/node/events", headers=n.h(), json={"job_id": jid, "event": {"type": "token", "token": "hi there"}})
            await c.post("/v1/node/events", headers=n.h(), json={"job_id": jid, "event": {"type": "completed", "tokens": 2}})
            r = await asyncio.wait_for(req, 10)
            j = await r.json()
            assert r.status == 200 and j["message"]["content"] == "hi there" and j["done"] and j["eval_count"] == 2
            # audit log: metadata only, enroll-token protected
            assert (await c.get("/v1/bridge/requests")).status == 401
            a = await (await c.get("/v1/bridge/requests", headers={"Authorization": "Bearer " + ENROLL})).json()
            e = a["requests"][-1]
            assert e["has_untrusted_notes"] and e["node"] == "sim-node" and "hello" not in json.dumps(a)
        finally:
            await c.close()
            await srv.close()
    run(go())


def test_unknown_model_is_refused():
    async def go():
        gw = FakeGateway()
        b, c, srv = await started(cfg(), gw)
        try:
            n = SimNode(c)
            await n.connect()
            body = json.dumps({"model": "other:7b", "messages": [{"role": "user", "content": "x"}]}).encode()
            r = await c.post(f"/n/{n.peer_id}/api/chat", data=body, headers=sign_gw(body))
            assert r.status == 503
        finally:
            await c.close()
            await srv.close()
    run(go())
